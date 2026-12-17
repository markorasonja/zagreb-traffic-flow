package traffic

import (
	"math"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

const (
	laneWidth = 3.2
	// Longest rigid part of trams and buses.
	partLength = 13.0
)

// View describes a vehicle for drawing.
type View struct {
	ID      uint32
	Kind    Kind
	X, Y    float32
	Angle   float32
	Length  float32
	Braking bool
	// Trouble is 1 for a breakdown and 2 for a crash.
	Trouble uint8
	Line    int32
}

// pointOn returns a point at a distance along a line, moved to the right.
func pointOn(points []city.Point, distance, right float32) (x, y, angle float32) {
	for i := 1; ; i++ {
		a, b := points[i-1], points[i]
		dx, dy := b.X-a.X, b.Y-a.Y
		step := float32(math.Hypot(float64(dx), float64(dy)))
		if distance <= step || i == len(points)-1 {
			if step == 0 {
				return a.X, a.Y, 0
			}
			dx, dy = dx/step, dy/step
			return a.X + dx*distance + dy*right, a.Y + dy*distance - dx*right, float32(math.Atan2(float64(dy), float64(dx)))
		}
		distance -= step
	}
}

func laneOffset(edge *city.Edge, lane uint8) float32 {
	return edge.Offset + float32(lane)*laneWidth
}

func (e *Engine) place(v *vehicle) (x, y float32) {
	x, y, _ = e.pose(v)
	return x, y
}

// pose returns the middle of a vehicle and its direction.
func (e *Engine) pose(v *vehicle) (x, y, angle float32) {
	edge := &e.city.Edges[v.edge]
	position := v.position - v.length/2
	right := laneOffset(edge, v.lane) + v.shift
	if position >= 0 || v.came == none {
		return pointOn(edge.Points, max(position, 0), right)
	}
	m := &e.city.Moves[v.came]
	from := &e.city.Edges[m.From]
	// The lane before the junction is not kept, so a similar one is used.
	before := laneOffset(from, min(v.lane, from.Lanes-1))
	if at := m.Length + position; at >= 0 && len(m.Points) > 1 {
		t := at / max(m.Length, 0.1)
		return pointOn(m.Points, at, before+(right-before)*t)
	}
	return pointOn(from.Points, max(from.Length+m.Length+position, 0), before)
}

// Views calls use for every vehicle inside the rectangle.
func (e *Engine) Views(minX, minY, maxX, maxY float32, use func(View)) {
	for i := range e.vehicles {
		v := &e.vehicles[i]
		if !v.alive {
			continue
		}
		// Points of the edge are checked first, as most vehicles are out of sight.
		if box := &e.boxes[v.edge]; box[2] < minX || box[0] > maxX || box[3] < minY || box[1] > maxY {
			continue
		}
		x, y, angle := e.pose(v)
		if x < minX || x > maxX || y < minY || y > maxY {
			continue
		}
		use(View{
			ID: v.id, Kind: v.kind, X: x, Y: y, Angle: angle, Length: v.length,
			Braking: v.acceleration < -0.8 || v.speed < 0.3, Trouble: uint8(v.trouble), Line: none,
		})
	}
	for i := range e.units {
		u := &e.units[i]
		pattern := &e.city.Patterns[e.city.Runs[u.run].Pattern]
		kind := Bus
		if u.tram {
			kind = Tram
		}
		// Long vehicles bend, so they are drawn in parts.
		parts := int(math.Ceil(float64(u.length) / partLength))
		length := u.length / float32(parts)
		for part := range parts {
			x, y, angle := along(pattern.Points, pattern.Distances, max(u.position-(float32(part)+0.5)*length, 0))
			if x < minX || x > maxX || y < minY || y > maxY {
				continue
			}
			use(View{
				ID: 1<<31 | uint32(u.run)<<3 | uint32(part), Kind: kind, X: x, Y: y, Angle: angle, Length: length,
				Braking: u.speed < 0.3 && part == parts-1, Line: pattern.Line,
			})
		}
	}
}

// Walker describes people on a crossing. Progress goes from 0 to 1.
type Walker struct {
	X, Y, Angle float32
	Progress    float32
	Width       float32
	Seed        uint32
}

// crossed returns the width of the road that people cross at an edge.
func (e *Engine) crossed(edge *city.Edge) float32 {
	width := float32(edge.Lanes) * laneWidth
	if edge.Reverse >= 0 {
		width += float32(e.city.Edges[edge.Reverse].Lanes) * laneWidth
	}
	return width
}

// walkersAtLights calls use where people cross next to traffic that has just got a green light.
func (e *Engine) walkersAtLights(minX, minY, maxX, maxY float32, use func(Walker)) {
	now := float32(e.Time())
	if !lightsOn(now) {
		return
	}
	for i := range e.city.Edges {
		edge := &e.city.Edges[i]
		if box := &e.boxes[i]; !e.signal[edge.To] || edge.Class >= city.Motorway || edge.Length < 12 ||
			box[2] < minX || box[0] > maxX || box[3] < minY || box[1] > maxY {
			continue
		}
		time := e.crossingTime(edge.To, float64(now))
		state, _, since := e.lightFor(edge.To, 1-edge.Phase&1, false, now)
		if state != Green || since > time || time < 4 {
			continue
		}
		x, y, angle := pointOn(edge.Points, edge.Length-3, 0)
		if x < minX || x > maxX || y < minY || y > maxY {
			continue
		}
		use(Walker{X: x, Y: y, Angle: angle, Progress: since / time, Width: e.crossed(edge), Seed: uint32(i)})
	}
}

// Walkers calls use for every crossing in use inside the rectangle.
func (e *Engine) Walkers(minX, minY, maxX, maxY float32, use func(Walker)) {
	e.walkersAtLights(minX, minY, maxX, maxY, use)
	now := float32(e.Time())
	k := -1
	for i := range e.city.Edges {
		edge := &e.city.Edges[i]
		for _, c := range edge.Crossings {
			k++
			if e.occupied[k] <= now || edge.Reverse >= 0 && edge.Reverse < int32(i) && len(e.city.Edges[edge.Reverse].Crossings) > 0 {
				continue
			}
			x, y, angle := pointOn(edge.Points, c.Position, 0)
			if x < minX || x > maxX || y < minY || y > maxY {
				continue
			}
			use(Walker{X: x, Y: y, Angle: angle, Progress: 1 - (e.occupied[k]-now)/walkTime, Width: e.crossed(edge), Seed: uint32(k)})
		}
	}
}

// Light describes the traffic light at the end of an edge.
type Light struct {
	X, Y  float32
	State uint8
}

const (
	Red uint8 = iota
	Yellow
	Green
	Flashing
)

// Lights calls use for every traffic light inside the rectangle.
func (e *Engine) Lights(minX, minY, maxX, maxY float32, use func(Light)) {
	now := float32(e.Time())
	for i := range e.city.Edges {
		edge := &e.city.Edges[i]
		if !e.signal[edge.To] {
			continue
		}
		end := edge.Points[len(edge.Points)-1]
		if end.X < minX || end.X > maxX || end.Y < minY || end.Y > maxY {
			continue
		}
		x, y, _ := pointOn(edge.Points, edge.Length, laneOffset(edge, edge.Lanes-1)+3)
		state, _, _ := e.lightFor(edge.To, edge.Phase, false, now)
		if !lightsOn(now) {
			state = Flashing
		}
		use(Light{X: x, Y: y, State: state})
	}
}

// Usual waiting times in seconds that are not shown as congestion.
const (
	usualRed   = 25
	usualYield = 5
)

// Flow writes the state of every edge: 0 without vehicles, otherwise from 1 (standing) to 255 (free).
func (e *Engine) Flow(flow []uint8) {
	for i := range flow {
		flow[i] = 0
		if e.closed[i] {
			continue
		}
		usual := e.freeTime[i] + usualYield
		if e.signal[e.city.Edges[i].To] {
			usual = e.freeTime[i] + usualRed
		}
		if ratio := usual / e.times[i]; ratio < 0.985 || e.counts[i] > 0 {
			flow[i] = uint8(1 + 254*min(max(ratio, 0), 1))
		}
	}
}

// Transit returns the number of trams and buses on their way.
func (e *Engine) Transit() (trams, buses int) {
	for i := range e.units {
		if e.units[i].tram {
			trams++
		} else {
			buses++
		}
	}
	return trams, buses
}
