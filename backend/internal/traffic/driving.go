package traffic

import (
	"math"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

func (d *driver) softness() float32 {
	return 1 / (2 * float32(math.Sqrt(float64(d.acceleration*d.deceleration))))
}

// plan decides the acceleration of every vehicle from the current state.
func (e *Engine) plan(from, to int, result *workResult) {
	now := float32(e.Time())
	gapFactor := float32(e.weather.gap * e.settings.Caution)
	speedFactor := float32(e.weather.speed)
	grip := float32(e.weather.acceleration)
	for i := from; i < to; i++ {
		v := &e.vehicles[i]
		if !v.alive {
			continue
		}
		if v.trouble != noTrouble {
			v.acceleration, v.room = -hardDeceleration, 2
			if v.speed > 0 {
				v.room = 30
			}
			continue
		}
		edge := &e.city.Edges[v.edge]
		d := &v.driver
		braking := v.speed*v.speed/(2*d.deceleration) + v.speed*d.gap + 12
		distance := edge.Length - v.position

		wanted := edge.Speed * d.speed * speedFactor
		if v.position < 0 && v.came != none {
			wanted = min(wanted, e.city.Moves[v.came].Speed*speedFactor*1.1)
		}
		brake, room := float32(0), float32(1000)
		slow := false
		if v.ahead != none {
			a := &e.vehicles[v.ahead]
			gap := a.position - a.length - v.position
			brake = d.follow(v.speed, gap, a.speed, gapFactor)
			room = gap - 0.3
			slow = gap < 40 && a.speed < wanted*0.6
		}

		v.mayGo, v.noRoom = false, false
		if v.move != none {
			m := &e.city.Moves[v.move]
			if limit := m.Speed * d.speed * speedFactor; v.speed > limit && distance < braking*1.5 {
				need := (v.speed*v.speed - limit*limit) / (2 * max(distance, 2))
				if need > d.deceleration*0.6 {
					brake = max(brake, 1+need/d.acceleration)
				}
			}
			if edge.Lanes > 1 && distance < max(90, v.speed*5) {
				brake = max(brake, e.besides(v, edge, gapFactor))
			}
			if v.ahead == none && distance < braking+20 {
				v.mayGo, v.noRoom = e.mayGo(v, m, distance, now)
				if v.mayGo {
					gap, speed := e.gapBehind(v, m, distance)
					brake = max(brake, d.follow(v.speed, gap, speed, gapFactor))
					room = min(room, gap-0.3)
				} else {
					brake = max(brake, d.follow(v.speed, distance+1, 0, gapFactor))
					room = min(room, distance)
				}
			}
		}

		// People on crossings go first when there is enough distance to stop.
		for c := range edge.Crossings {
			gap := edge.Crossings[c].Position - 1.5 - v.position
			if gap < 0 || gap > braking || e.occupied[e.firstCrossing[v.edge]+int32(c)] < now {
				continue
			}
			if gap > v.speed*v.speed/(2*4.5) {
				brake = max(brake, d.follow(v.speed, gap+1, 0, 1))
				room = min(room, gap)
			}
		}

		// Trams and buses in the same lane.
		for u := e.unitHead[v.edge]; u != none; u = e.units[u].next {
			t := &e.units[u]
			if t.lane != v.lane || !t.shared {
				continue
			}
			if gap := t.edgePosition - t.length - v.position; gap > -t.length*0.5 && gap < braking+40 {
				brake = max(brake, d.follow(v.speed, gap, t.speed, gapFactor))
				room = min(room, max(gap-0.3, 0))
				slow = slow || gap < 30 && t.speed < 3
			}
		}

		ratio := v.speed / max(wanted, 0.5)
		a := d.acceleration * grip * (1 - ratio*ratio*ratio*ratio - brake)
		v.acceleration = max(a, -hardDeceleration)
		v.room = max(room, 0)

		if edge.Lanes > 1 && v.position > 2 && (e.tick+int64(i))%3 == 0 && distance > 5 &&
			(slow && distance > 15 || distance < 600 && e.wantedLane(v, edge) != v.lane) {
			result.changing = append(result.changing, int32(i))
		}
	}
}

// drive moves every vehicle by its planned acceleration.
func (e *Engine) drive(from, to int, result *workResult) {
	for i := from; i < to; i++ {
		v := &e.vehicles[i]
		if !v.alive {
			continue
		}
		speed := max(v.speed+v.acceleration*TimeStep, 0)
		step := (v.speed + speed) / 2 * TimeStep
		if step > v.room {
			step = v.room
			speed = min(speed, step/TimeStep)
		}
		v.speed = speed
		v.stuck = v.noRoom
		v.position += step
		v.driven += step
		if v.shift != 0 {
			v.shift *= 0.75
			if v.shift < 0.05 && v.shift > -0.05 {
				v.shift = 0
			}
		}
		if speed < 0.5 {
			v.waited += TimeStep
		} else if speed > 3 {
			v.waited = 0
		}
		result.millimetres += int64(step * 1000)

		edge := &e.city.Edges[v.edge]
		target := &e.trips.targets[v.destination]
		missed := v.waited > missTime && edge.Lanes > 1 && edge.Length-v.position < 80 && e.wantedLane(v, edge) != v.lane
		if missed || v.position >= edge.Length || v.edge == target.edge && v.position >= target.position || v.waited > detourTime {
			result.leaving = append(result.leaving, int32(i))
		}
	}
}

// lightFor returns the light for vehicles of a phase and the time since it turned green.
// Protected left turns go while the opposite direction has a red light.
func (e *Engine) lightFor(junction int32, phase uint8, left bool, now float32) (state uint8, protected bool, since float32) {
	cycle := float32(e.settings.Cycle)
	if e.large[junction] {
		cycle *= 4.0 / 3
	}
	usable := cycle - 2*(yellowTime+clearTime)
	main := usable * e.mainShare[junction]
	at := float32(math.Mod(float64(now+e.offset[junction])+1e6*float64(cycle), float64(cycle)))
	length := main
	if phase == 1 {
		at -= main + yellowTime + clearTime
		length = usable - main
	}
	if at < 0 {
		return Red, false, 0
	}
	if e.leftPhase[junction][phase&1] {
		straight := length - min(max(length*0.3, 8), 15) - yellowTime
		if left {
			protected = at >= straight+yellowTime
		} else {
			length = straight
		}
	}
	switch {
	case at < length:
		return Green, protected, at
	case at < length+yellowTime:
		return Yellow, protected, at
	}
	return Red, false, at
}

// lightsOn reports whether traffic lights work normally. Late at night they flash yellow.
func lightsOn(now float32) bool {
	hour := math.Mod(float64(now)/3600, 24)
	return hour >= 5 && hour < 23
}

// mayGo decides whether the first vehicle in a lane may enter the junction.
func (e *Engine) mayGo(v *vehicle, m *city.Move, distance, now float32) (allowed, noRoom bool) {
	if e.closed[m.To] {
		return false, true
	}
	from := &e.city.Edges[v.edge]
	junction := from.To
	signal := e.signal[junction] && lightsOn(now)
	left := m.Angle > 0.6
	turning := left || m.Angle < -0.6
	protected := false
	if signal {
		var state uint8
		var since float32
		state, protected, since = e.lightFor(junction, from.Phase, left, now)
		switch {
		case state == Yellow:
			if distance > v.speed*v.speed/(2*3.5) {
				return false, false
			}
		case state != Green:
			return false, false
		case v.speed < 1 && since < v.driver.reaction:
			return false, false
		case turning && since < e.crossingTime(junction, float64(now)):
			return false, false
		}
	}

	// The road behind the junction must have room, unless its last vehicle is moving away.
	lane := e.firstLane[m.To] + int32(v.nextLane)
	if last := e.tail[lane]; last != none && e.conflict[v.move] {
		l := &e.vehicles[last]
		need := min(v.length+minGap, e.city.Edges[m.To].Length-1)
		if l.position-l.length < need && l.speed < 1.5 {
			return false, true
		}
	}
	if len(m.Yields) == 0 || protected {
		return true, false
	}

	// Drivers accept smaller gaps the longer they wait.
	gap := max(4.2*v.driver.patience-v.waited*0.07, 1)
	if distance > 25 {
		return true, false
	}
	// In slow traffic vehicles from two roads merge one by one.
	zipper := false
	if last := e.tail[lane]; last != none {
		zipper = e.vehicles[last].speed < 8 && e.vehicles[last].came != v.move
	}
	for _, y := range m.Yields {
		other := &e.city.Moves[y]
		merging := other.To == m.To
		if merging && zipper {
			continue
		}
		first := e.firstLane[other.From]
		length := e.city.Edges[other.From].Length
		for lane := first; lane < first+int32(e.city.Edges[other.From].Lanes); lane++ {
			h := e.head[lane]
			if h == none {
				continue
			}
			o := &e.vehicles[h]
			if o.move != y || o.stuck || o.trouble != noTrouble || merging && o.nextLane != v.nextLane || o.speed < 0.5 && o.waited > 6 && v.waited > o.waited {
				continue
			}
			if time := (length - o.position) / max(o.speed, 4); time < gap {
				return false, false
			}
		}
		// Vehicles still in the junction.
		first = e.firstLane[other.To]
		for lane := first; lane < first+int32(e.city.Edges[other.To].Lanes); lane++ {
			if merging && lane != first+int32(v.nextLane) {
				continue
			}
			if t := e.tail[lane]; t != none && e.vehicles[t].came == y && e.vehicles[t].position < 0 {
				return false, false
			}
		}
	}
	return true, false
}

// besides makes room for the next vehicle in other lanes that aims for the same lane.
func (e *Engine) besides(v *vehicle, edge *city.Edge, gapFactor float32) float32 {
	brake := float32(0)
	first := e.firstLane[v.edge]
	for lane := uint8(0); lane < edge.Lanes; lane++ {
		if lane == v.lane {
			continue
		}
		next := none
		for h := e.head[first+int32(lane)]; h != none; h = e.vehicles[h].behind {
			o := &e.vehicles[h]
			if o.position < v.position || o.position == v.position && lane > v.lane {
				break
			}
			if o.move == v.move && o.nextLane == v.nextLane && o.trouble == noTrouble {
				next = h
			}
		}
		if next != none {
			o := &e.vehicles[next]
			gap := max(o.position-o.length-v.position, minGap)
			brake = max(brake, min(v.driver.follow(v.speed, gap, o.speed, gapFactor*0.5), 1.1))
		}
	}
	return brake
}

// crossingTime is how long people on foot delay turning vehicles after green.
func (e *Engine) crossingTime(junction int32, now float64) float32 {
	people := float64(e.city.Junctions[junction].Pedestrians) * atTime(&walking, now) * e.settings.Pedestrians * e.weather.walking
	return float32(math.Min(3+people*5, 16))
}

// gapBehind returns the distance to the last vehicle on the next edge and its speed.
func (e *Engine) gapBehind(v *vehicle, m *city.Move, distance float32) (gap, speed float32) {
	gap, speed = 1000, 0
	start := distance + m.Length
	if last := e.tail[e.firstLane[m.To]+int32(v.nextLane)]; last != none {
		l := &e.vehicles[last]
		gap, speed = start+l.position-l.length, l.speed
	}
	for u := e.unitHead[m.To]; u != none; u = e.units[u].next {
		t := &e.units[u]
		if t.lane == v.nextLane && t.shared {
			if g := start + t.edgePosition - t.length; g > 0 && g < gap {
				gap, speed = g, t.speed
			}
		}
	}
	return gap, speed
}

// leaveEdge handles vehicles that reached the end of an edge, arrived or wait too long.
func (e *Engine) leaveEdge(i int32, now float64) {
	v := &e.vehicles[i]
	edge := &e.city.Edges[v.edge]
	target := &e.trips.targets[v.destination]
	if v.edge == target.edge && v.position >= target.position {
		e.metrics.arrive(v, now)
		e.remove(i)
		return
	}
	if v.trouble != noTrouble {
		return
	}
	if v.waited > missTime && edge.Lanes > 1 && v.position < edge.Length && e.wantedLane(v, edge) != v.lane {
		e.missTurn(v, edge)
	}
	if v.position < edge.Length-1 || !v.mayGo || v.ahead != none {
		if v.position > edge.Length {
			v.position, v.speed = edge.Length, 0
		}
		if v.waited > abandonTime {
			e.metrics.abandoned++
			e.remove(i)
		} else if v.waited > detourTime && v.ahead == none && (v.noRoom || v.waited > 3*detourTime) && int(v.waited)%15 == 0 {
			e.findDetour(v)
		}
		return
	}
	if v.position < edge.Length {
		return
	}

	m := &e.city.Moves[v.move]
	position := v.position - edge.Length - m.Length
	lane := e.firstLane[m.To] + int32(v.nextLane)
	if last := e.tail[lane]; last != none {
		l := &e.vehicles[last]
		if l.position-l.length < position+0.5 {
			v.position, v.speed = edge.Length, min(v.speed, l.speed)
			return
		}
	}
	if edge.Bridge >= 0 && e.city.Edges[m.To].Bridge != edge.Bridge {
		e.metrics.cross(int(edge.Bridge))
	}
	e.unlink(i)
	v.edge, v.lane, v.came = m.To, v.nextLane, v.move
	v.position = position
	v.freeTime += e.freeTime[v.edge] + e.moveTime[v.came]
	e.linkLast(i)
	e.chooseMove(v)
}
