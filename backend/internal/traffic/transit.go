package traffic

import (
	"math"
	"slices"
	"sort"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

const (
	stopTime     = 18.0
	tramSpeed    = 50 / 3.6
	busSpeed     = 50 / 3.6
	transitRange = 120
	// Stuck trams and buses are let through after this time.
	transitPatience = 240.0
)

// unit is a tram or a bus on its journey.
type unit struct {
	run      int32
	tram     bool
	span     int32
	nextStop int32
	position float32
	speed    float32
	length   float32
	wait     float32
	stuck    float32
	late     float32
	done     bool

	// Place on the road, if the path follows one.
	edge         int32
	edgePosition float32
	lane         uint8
	shared       bool
	next         int32
}

// moveUnits drives trams and buses by the timetable.
func (e *Engine) moveUnits(now float64) {
	runs := e.city.Runs
	for e.settings.Transit && e.nextRun < len(runs) && float64(runs[e.nextRun].Departures[0]) <= now {
		run := &runs[e.nextRun]
		pattern := &e.city.Patterns[run.Pattern]
		u := unit{run: int32(e.nextRun), nextStop: 1, position: pattern.Stops[0], edge: none, next: none}
		u.tram = e.city.Lines[pattern.Line].Tram
		u.length = kinds[Bus].length
		if u.tram {
			u.length = kinds[Tram].length
		}
		// Journeys that began before the simulation start on the way.
		for int(u.nextStop) < len(run.Departures)-1 && float64(run.Departures[u.nextStop]) < now {
			u.position = pattern.Stops[u.nextStop]
			u.nextStop++
		}
		if float64(run.Departures[len(run.Departures)-1]) > now {
			e.units = append(e.units, u)
		}
		e.nextRun++
	}
	// Units stay in place while they move, as they are linked by index.
	for i := range e.units {
		e.units[i].done = !e.moveUnit(&e.units[i], now)
	}
	e.units = slices.DeleteFunc(e.units, func(u unit) bool { return u.done })
	e.placeUnits()
}

// placeUnits links units to edges so that other vehicles can see them.
func (e *Engine) placeUnits() {
	for i := range e.unitHead {
		e.unitHead[i] = none
	}
	for i := range e.units {
		u := &e.units[i]
		if u.edge != none {
			u.next = e.unitHead[u.edge]
			e.unitHead[u.edge] = int32(i)
		}
	}
}

func (e *Engine) moveUnit(u *unit, now float64) bool {
	run := &e.city.Runs[u.run]
	pattern := &e.city.Patterns[run.Pattern]
	if int(u.nextStop) >= len(pattern.Stops) {
		return false
	}
	if u.wait > 0 {
		u.wait -= TimeStep
		if u.wait <= 0 && now < float64(run.Departures[u.nextStop-1])-20 {
			u.wait = TimeStep
		}
		u.speed = 0
		return true
	}
	limit, kind := float32(busSpeed), Bus
	if u.tram {
		limit, kind = tramSpeed, Tram
	}
	limit *= float32(math.Sqrt(e.weather.speed))
	comfortable := kinds[kind].deceleration

	// Slow down for the next stop.
	gap := pattern.Stops[u.nextStop] - u.position
	speed := min(limit, u.speed+kinds[kind].acceleration*TimeStep)
	speed = min(speed, float32(math.Sqrt(float64(2*comfortable*max(gap, 0.2)))))
	if room := e.unitRoom(u, pattern.Spans, float32(now), &speed); room >= 0 {
		speed = min(speed, float32(math.Sqrt(float64(2*comfortable*room))))
		speed = min(speed, room/TimeStep)
	}
	if speed < 0.3 {
		u.stuck += TimeStep
	} else if speed > 3 {
		u.stuck = 0
	}
	u.speed = speed
	u.position += speed * TimeStep
	e.updateSpan(u, pattern.Spans)

	if u.position >= pattern.Stops[u.nextStop]-1 {
		u.late = float32(now - float64(run.Departures[u.nextStop]))
		u.nextStop++
		u.wait = stopTime
		if int(u.nextStop) == len(pattern.Stops) {
			e.metrics.late(u.late)
			return false
		}
	}
	return true
}

func (e *Engine) updateSpan(u *unit, spans []city.Span) {
	for int(u.span) < len(spans) && spans[u.span].End < u.position {
		u.span++
	}
	u.edge = none
	if int(u.span) == len(spans) || spans[u.span].Start > u.position {
		return
	}
	s := &spans[u.span]
	u.edge, u.shared = s.Edge, s.Shared
	t := (u.position - s.Start) / (s.End - s.Start)
	u.edgePosition = s.EdgeStart + (s.EdgeEnd-s.EdgeStart)*t
	u.lane = 0
	if !u.tram {
		u.lane = e.city.Edges[s.Edge].Lanes - 1
	}
}

// unitRoom returns the free distance ahead, or a negative number if nothing is near.
func (e *Engine) unitRoom(u *unit, spans []city.Span, now float32, speed *float32) float32 {
	if u.stuck > transitPatience {
		return -1
	}
	room := float32(-1)
	limit := func(distance float32) {
		distance = max(distance, 0)
		if room < 0 || distance < room {
			room = distance
		}
	}
	for i := int(u.span); i < len(spans) && spans[i].Start < u.position+transitRange; i++ {
		s := &spans[i]
		at := u.edgePosition
		offset := float32(0)
		if i > int(u.span) || u.edge == none {
			at, offset = s.EdgeStart-0.1, s.Start-u.position
		}
		edge := &e.city.Edges[s.Edge]
		lane := uint8(0)
		if !u.tram {
			lane = edge.Lanes - 1
		}
		if s.Shared {
			// Vehicles ahead in the same lane.
			closest := none
			for v := e.tail[e.firstLane[s.Edge]+int32(lane)]; v != none; v = e.vehicles[v].ahead {
				if e.vehicles[v].position > at+0.5 {
					closest = v
					break
				}
			}
			if closest != none {
				c := &e.vehicles[closest]
				if !(c.trouble != noTrouble && (edge.Lanes > 1 || u.stuck > 60)) {
					limit(offset + c.position - c.length - at - minGap + c.speed*1.2)
				}
			}
		}
		for o := e.unitHead[s.Edge]; o != none; o = e.units[o].next {
			other := &e.units[o]
			if other.run != u.run && other.tram == u.tram && other.edgePosition > at {
				limit(offset + other.edgePosition - other.length - at - minGap)
			}
		}
		// Traffic lights.
		last := i+1 == len(spans) || spans[i+1].Edge != s.Edge
		if last && s.EdgeEnd > edge.Length-15 && e.signal[edge.To] && lightsOn(now) {
			distance := s.End - u.position
			state, _, _ := e.lightFor(edge.To, edge.Phase, false, now)
			if state != Green && distance > 0 && distance >= u.speed*u.speed/(2*2.5) {
				limit(distance - 1)
			}
		}
		if s.Shared && room < 0 || room > 60 {
			for k, c := range edge.Crossings {
				if d := c.Position - 2 - at; d > 0 && d > u.speed*u.speed/4 && e.occupied[e.firstCrossing[s.Edge]+int32(k)] > now {
					limit(offset + d)
				}
			}
		}
	}
	return room
}

// along returns a point and direction on a path.
func along(points []city.Point, distances []float32, position float32) (x, y, angle float32) {
	i := sort.Search(len(distances), func(i int) bool { return distances[i] >= position })
	i = max(1, min(i, len(points)-1))
	a, b := points[i-1], points[i]
	t := float32(0)
	if step := distances[i] - distances[i-1]; step > 0 {
		t = (position - distances[i-1]) / step
	}
	return a.X + (b.X-a.X)*t, a.Y + (b.Y-a.Y)*t, float32(math.Atan2(float64(b.Y-a.Y), float64(b.X-a.X)))
}
