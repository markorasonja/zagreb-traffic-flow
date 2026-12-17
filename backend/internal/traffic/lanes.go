package traffic

import (
	"cmp"
	"math"
	"math/bits"
	"slices"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

// missTurn lets a driver continue in the current lane and find another way later.
func (e *Engine) missTurn(v *vehicle, edge *city.Edge) {
	if e.city.Moves[v.move].Lanes&(1<<v.lane) == 0 {
		for m := edge.FirstMove; m < edge.FirstMove+edge.MoveCount; m++ {
			to := e.city.Moves[m].To
			if e.city.Moves[m].Lanes&(1<<v.lane) != 0 && !e.shut[to] && e.live.reaches(v.destination, to) {
				v.move, v.informed = m, true
				break
			}
		}
	}
	last := int8(e.city.Edges[e.city.Moves[v.move].To].Lanes) - 1
	v.nextLane = uint8(max(0, min(int8(v.lane)+e.laneShift[v.move], last)))
}

// findDetour sends a blocked vehicle another way that has room.
func (e *Engine) findDetour(v *vehicle) {
	edge := &e.city.Edges[v.edge]
	v.informed = true
	best, shortest := none, float32(math.Inf(1))
	for m := edge.FirstMove; m < edge.FirstMove+edge.MoveCount; m++ {
		to := e.city.Moves[m].To
		if m == v.move || e.shut[to] || !e.live.reaches(v.destination, to) {
			continue
		}
		if t := e.tail[e.firstLane[to]]; t != none && e.vehicles[t].speed < 1 && e.vehicles[t].position < v.length*2+5 {
			continue
		}
		if cost := e.times[to]; cost < shortest {
			best, shortest = m, cost
		}
	}
	if best != none {
		v.move = best
		v.nextLane = e.pickLane(v, best)
		v.waited = detourTime / 2
	}
}

// chooseMove plans the way through the next junction.
func (e *Engine) chooseMove(v *vehicle) {
	v.move = e.route(v, v.edge)
	if v.move != none {
		v.nextLane = e.pickLane(v, v.move)
	}
}

// route returns the move a driver takes at the end of an edge.
func (e *Engine) route(v *vehicle, edge int32) int32 {
	target := &e.trips.targets[v.destination]
	if edge == target.edge {
		return none
	}
	ed := &e.city.Edges[edge]
	if !v.informed {
		if step := e.habits[v.habit].step(v.destination, edge); step != unreachable {
			if m := ed.FirstMove + int32(step); !e.shut[e.city.Moves[m].To] {
				return m
			}
		}
		// A closed road makes drivers look for information.
		v.informed = true
	}
	if step := e.live.step(v.destination, edge); step != unreachable {
		if m := ed.FirstMove + int32(step); !e.closed[e.city.Moves[m].To] {
			return m
		}
	}
	for m := ed.FirstMove; m < ed.FirstMove+ed.MoveCount; m++ {
		if !e.closed[e.city.Moves[m].To] {
			return m
		}
	}
	return ed.FirstMove
}

// pickLane chooses a lane on the next edge that suits the move after it.
func (e *Engine) pickLane(v *vehicle, move int32) uint8 {
	to := e.city.Moves[move].To
	edge := &e.city.Edges[to]
	if edge.Lanes == 1 {
		return 0
	}
	allowed := e.suitableLanes(v, to, 0, 0)
	natural := max(0, min(int8(v.lane)+e.laneShift[move], int8(edge.Lanes)-1))
	// Drivers stay in their lane unless they would join a queue.
	if allowed&(1<<natural) != 0 {
		t := e.tail[e.firstLane[to]+int32(natural)]
		if t == none || e.vehicles[t].speed > 3 || e.vehicles[t].position > 50 {
			return uint8(natural)
		}
	}
	best, most := uint8(0), float32(-1e9)
	for lane := uint8(0); lane < edge.Lanes; lane++ {
		if allowed&(1<<lane) == 0 {
			continue
		}
		room := edge.Length
		if t := e.tail[e.firstLane[to]+int32(lane)]; t != none {
			room = e.vehicles[t].position + e.vehicles[t].speed*4
		}
		// Changing lanes is worth it only for a much shorter queue.
		difference := int8(lane) - natural
		if difference < 0 {
			difference = -difference
		}
		if score := min(room, 80) - 25*float32(difference); score > most {
			best, most = lane, score
		}
	}
	return best
}

// suitableLanes returns the lanes of an edge that lead along the route without late lane changes.
func (e *Engine) suitableLanes(v *vehicle, edge int32, depth int, distance float32) uint8 {
	const farthest, deepest = 300, 4
	ed := &e.city.Edges[edge]
	all := uint8(1<<ed.Lanes - 1)
	// Looking ahead must not change what the driver knows.
	informed := v.informed
	move := e.route(v, edge)
	v.informed = informed
	if move == none {
		return all
	}
	m := &e.city.Moves[move]
	distance += ed.Length
	if depth == deepest || distance > farthest {
		return m.Lanes
	}
	next := e.suitableLanes(v, m.To, depth+1, distance)
	last := int8(e.city.Edges[m.To].Lanes) - 1
	suitable := uint8(0)
	for lane := range int8(ed.Lanes) {
		if m.Lanes&(1<<lane) != 0 && next&(1<<max(0, min(lane+e.laneShift[move], last))) != 0 {
			suitable |= 1 << lane
		}
	}
	if suitable == 0 {
		return m.Lanes
	}
	return suitable
}

// laneShifts returns how lanes before every move continue after it.
func laneShifts(c *city.City) []int8 {
	shifts := make([]int8, len(c.Moves))
	straight := make([][]int32, len(c.Edges))
	for i := range c.Moves {
		m := &c.Moves[i]
		from, to := &c.Edges[m.From], &c.Edges[m.To]
		switch {
		case m.Angle > 0.6:
		case m.Angle < -0.6:
			shifts[i] = int8(to.Lanes) - int8(from.Lanes)
		default:
			straight[m.To] = append(straight[m.To], int32(i))
		}
	}
	for e, moves := range straight {
		to := &c.Edges[e]
		if len(moves) == 1 {
			m := &c.Moves[moves[0]]
			shift := -int8(bits.TrailingZeros8(m.Lanes))
			// Lanes added on the left lead only to left turns.
			if added := int8(to.Lanes) - int8(c.Edges[m.From].Lanes); added > 0 {
				left := added
				for _, next := range c.Moves[to.FirstMove : to.FirstMove+to.MoveCount] {
					if next.Angle <= 0.6 {
						left = min(left, int8(bits.TrailingZeros8(next.Lanes)))
					}
				}
				shift += left
			}
			shifts[moves[0]] = shift
			continue
		}
		// Roads that join keep their order from left to right.
		side := func(i int32) float64 {
			from := &c.Edges[c.Moves[i].From]
			x, y, _ := pointOn(from.Points, max(from.Length-30, 0), 0)
			start, next := to.Points[0], to.Points[1]
			angle := math.Atan2(float64(next.Y-start.Y), float64(next.X-start.X))
			return float64(x-start.X)*math.Sin(angle) - float64(y-start.Y)*math.Cos(angle)
		}
		slices.SortStableFunc(moves, func(a, b int32) int { return cmp.Compare(side(a), side(b)) })
		used := int8(0)
		for k, i := range moves {
			lanes := int8(c.Edges[c.Moves[i].From].Lanes)
			shifts[i] = min(used, int8(to.Lanes)-lanes)
			if k == len(moves)-1 {
				shifts[i] = int8(to.Lanes) - lanes
			}
			used += lanes
		}
	}
	return shifts
}

// wantedLane returns the lane that leads straight to the planned one after the junction.
func (e *Engine) wantedLane(v *vehicle, edge *city.Edge) uint8 {
	if v.move == none {
		return v.lane
	}
	return uint8(max(0, min(int8(v.nextLane)-e.laneShift[v.move], int8(edge.Lanes)-1)))
}

// changeLane moves a vehicle around a slower one or towards its exit if the next lane is free.
func (e *Engine) changeLane(i int32) {
	v := &e.vehicles[i]
	edge := &e.city.Edges[v.edge]
	wanted := int32(v.lane)
	if edge.Length-v.position < 600 {
		wanted = int32(e.wantedLane(v, edge))
	}
	allowed := uint8(1<<edge.Lanes - 1)
	blocked := v.ahead != none && e.vehicles[v.ahead].trouble != noTrouble
	if v.move != none && !blocked && edge.Length-v.position < 150 {
		allowed = e.city.Moves[v.move].Lanes
	}
	current := float32(1000)
	if v.ahead != none {
		a := &e.vehicles[v.ahead]
		current = a.position - a.length - v.position + a.speed*3
	}
	best, bestAhead, bestBehind, most := int32(-1), none, none, current+8
	if blocked {
		most = 4
	}
	for _, side := range [2]int32{-1, 1} {
		lane := int32(v.lane) + side
		towards := (wanted-int32(v.lane))*side > 0
		if lane < 0 || lane >= int32(edge.Lanes) || !towards && (allowed&(1<<lane) == 0 || wanted != int32(v.lane) && !blocked) {
			continue
		}
		ahead, behind := e.neighbours(e.firstLane[v.edge]+lane, v.position)
		room := float32(1000)
		if ahead != none {
			a := &e.vehicles[ahead]
			gap := a.position - a.length - v.position
			if gap < minGap+v.speed*0.5 || a.trouble != noTrouble {
				continue
			}
			room = gap + a.speed*3
		}
		if behind != none {
			b := &e.vehicles[behind]
			need := minGap + max(b.speed-v.speed, 0)*2.5 + b.speed*0.3
			if v.position-v.length-b.position < need {
				continue
			}
		}
		if towards {
			room += 2000
		}
		if room > most {
			best, bestAhead, bestBehind, most = lane, ahead, behind, room
		}
	}
	if best < 0 {
		return
	}
	e.unlink(i)
	v.shift = float32(int32(v.lane)-best) * 3.2
	v.lane = uint8(best)
	e.link(i, bestAhead, bestBehind)
}

// neighbours finds the vehicles around a position in a lane.
func (e *Engine) neighbours(lane int32, position float32) (ahead, behind int32) {
	ahead, behind = none, e.head[lane]
	for behind != none && e.vehicles[behind].position >= position {
		ahead, behind = behind, e.vehicles[behind].behind
	}
	return ahead, behind
}

func (e *Engine) link(i, ahead, behind int32) {
	v := &e.vehicles[i]
	lane := e.firstLane[v.edge] + int32(v.lane)
	v.ahead, v.behind = ahead, behind
	if ahead != none {
		e.vehicles[ahead].behind = i
	} else {
		e.head[lane] = i
	}
	if behind != none {
		e.vehicles[behind].ahead = i
	} else {
		e.tail[lane] = i
	}
}

func (e *Engine) linkLast(i int32) {
	v := &e.vehicles[i]
	e.link(i, e.tail[e.firstLane[v.edge]+int32(v.lane)], none)
}

func (e *Engine) unlink(i int32) {
	v := &e.vehicles[i]
	lane := e.firstLane[v.edge] + int32(v.lane)
	if v.ahead != none {
		e.vehicles[v.ahead].behind = v.behind
	} else {
		e.head[lane] = v.behind
	}
	if v.behind != none {
		e.vehicles[v.behind].ahead = v.ahead
	} else {
		e.tail[lane] = v.ahead
	}
}
