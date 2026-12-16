package simulation

import (
	"math"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/network"
)

const (
	// stopDistance is the distance from the stop line to the centre of an intersection.
	stopDistance = 5.0
	// clearDistance is how far behind a vehicle the centre must be before others may cross.
	clearDistance = 5.0

	stoppedSpeed    = 0.5
	equalPatience   = 5.0
	maxPatience     = 30.0
	sharpTurn       = math.Pi / 3
	slightTurn      = math.Pi / 6
	sharpTurnSpeed  = 20 / 3.6
	slightTurnSpeed = 35 / 3.6
)

// turn is a move from one road to the next.
type turn struct {
	from, to int
}

// permit allows a vehicle to cross an intersection until it has travelled far enough to clear it.
type permit struct {
	turn
	// stop is the distance travelled at the stop line where the vehicle has to wait without it.
	stop  float64
	until float64
}

type crossingVehicle struct {
	turn
	id   int
	room float64
}

// request is made by the first vehicle in line before an intersection.
// It covers several intersections when there is no room to stop between them.
type request struct {
	vehicle *vehicleState
	permits []permit
}

func (s *Simulation) addJunctions() {
	nodes := make(map[network.NodeID]int)
	for i := range s.roads {
		r := &s.roads[i]
		for _, id := range []network.NodeID{r.From, r.To} {
			if _, exists := nodes[id]; !exists {
				nodes[id] = len(nodes)
			}
		}
		r.startNode, r.endNode = nodes[r.From], nodes[r.To]
		r.stopLine = r.length - math.Min(stopDistance, r.length/2)
		last := len(r.Points) - 1
		r.startAngle = angle(r.Points[0], r.Points[1])
		r.endAngle = angle(r.Points[last], r.Points[last-1])
	}
	s.crossing = make([][]crossingVehicle, len(nodes))

	turns := make([][]turn, len(nodes))
	for i, r := range s.roads {
		for _, next := range r.next {
			turns[r.endNode] = append(turns[r.endNode], turn{i, next})
		}
	}
	for i := range s.roads {
		s.roads[i].junction = s.hasConflict(turns[s.roads[i].endNode])
	}
}

func (s *Simulation) hasConflict(turns []turn) bool {
	for i, a := range turns {
		for _, b := range turns[i+1:] {
			if s.conflict(a, b) {
				return true
			}
		}
	}
	return false
}

// angle returns the direction from a to b.
func angle(a, b network.Point) float64 {
	return math.Atan2(b.Y-a.Y, b.X-a.X)
}

// between returns the counterclockwise angle from a to b, from 0 to 2π.
func between(a, b float64) float64 {
	d := math.Mod(b-a, 2*math.Pi)
	if d < 0 {
		d += 2 * math.Pi
	}
	return d
}

// conflict reports whether two turns at the same node merge or cross.
func (s *Simulation) conflict(a, b turn) bool {
	if a.from == b.from {
		return false
	}
	if a.to == b.to {
		return true
	}
	// With driving on the right, vehicles enter left and leave right of the road line
	// as seen from the centre. Paths cross when their ends alternate around it.
	const side = 0.01
	start := s.roads[a.from].endAngle + side
	end := between(start, s.roads[a.to].startAngle-side)
	enter := between(start, s.roads[b.from].endAngle+side)
	leave := between(start, s.roads[b.to].startAngle-side)
	return (enter < end) != (leave < end)
}

// turnAngle is positive for left turns and negative for right turns.
func (s *Simulation) turnAngle(t turn) float64 {
	heading := s.roads[t.from].endAngle + math.Pi
	d := between(heading, s.roads[t.to].startAngle)
	if d > math.Pi {
		d -= 2 * math.Pi
	}
	return d
}

func turnSpeed(angle float64) float64 {
	switch angle = math.Abs(angle); {
	case angle > sharpTurn:
		return sharpTurnSpeed
	case angle > slightTurn:
		return slightTurnSpeed
	}
	return math.Inf(1)
}

func (v *vehicleState) hasPermit(t turn) bool {
	for _, p := range v.permits {
		if p.turn == t {
			return true
		}
	}
	return false
}

// nextStop finds the next intersection the vehicle may not cross yet.
// It returns its place in the route and the distance to the stop line,
// as long as the vehicle is close enough to need to brake.
func (s *Simulation) nextStop(v *vehicleState) (index int, distance float64, found bool) {
	braking := v.Speed*v.Speed/(2*v.Driver.ComfortDeceleration) +
		v.Speed*v.Driver.TimeGap + stopDistance
	road, start := v.road, -v.Position
	for i, next := range v.route {
		r := &s.roads[road]
		distance = start + r.stopLine
		if distance > braking {
			break
		}
		if r.junction && !v.hasPermit(turn{road, next}) {
			return i, distance, true
		}
		start += r.length
		road = next
	}
	return 0, 0, false
}

// grantPermits decides which vehicles may cross intersections.
func (s *Simulation) grantPermits() {
	for i := range s.crossing {
		s.crossing[i] = s.crossing[i][:0]
	}
	for i := range s.vehicles {
		v := &s.vehicles[i]
		s.revokePermits(v)
		active := v.permits[:0]
		for _, p := range v.permits {
			if v.travelled < p.until {
				active = append(active, p)
				s.addCrossing(v, p)
			}
		}
		v.permits = active
	}

	var requests []request
	byNode := make(map[int][]int)
	for i := range s.vehicles {
		r, ok := s.newRequest(&s.vehicles[i])
		if !ok {
			continue
		}
		for _, p := range r.permits {
			node := s.roads[p.from].endNode
			byNode[node] = append(byNode[node], len(requests))
		}
		requests = append(requests, r)
	}

	granted := make([]bool, len(requests))
	for i, r := range requests {
		if !s.mayCross(i, requests, byNode) {
			continue
		}
		granted[i] = true
		for _, p := range r.permits {
			r.vehicle.permits = append(r.vehicle.permits, p)
			s.addCrossing(r.vehicle, p)
		}
	}

	// Waiting times change only after all decisions, so they cannot affect each other.
	for i, r := range requests {
		if granted[i] {
			r.vehicle.waitingSteps = 0
		} else if r.vehicle.Speed < stoppedSpeed {
			r.vehicle.waitingSteps++
		}
	}
}

func (s *Simulation) addCrossing(v *vehicleState, p permit) {
	node := s.roads[p.from].endNode
	s.crossing[node] = append(s.crossing[node], crossingVehicle{
		turn: p.turn,
		id:   v.ID,
		room: v.Length + v.Driver.MinGap,
	})
}

// newRequest fails when another vehicle is first in line, a light is not green
// or there is no room behind the intersection.
func (s *Simulation) newRequest(v *vehicleState) (request, bool) {
	index, stopDistance, found := s.nextStop(v)
	if !found {
		return request{}, false
	}
	stop := v.travelled + stopDistance

	road, distance := v.road, s.roads[v.road].length-v.Position
	for _, next := range v.route[:index] {
		road = next
		distance += s.roads[next].length
	}
	first := turn{road, v.route[index]}
	if leader, gap, found := s.leader(v, v.order+1); found {
		ahead := &s.vehicles[leader]
		if gap+ahead.Length <= distance && !ahead.crosses(first.from) {
			return request{}, false
		}
	}

	r := request{vehicle: v, permits: []permit{s.newPermit(v, first, stop, distance)}}
	needed := s.neededRoom(v, first)
	start := 0.0
	for i := index; ; i++ {
		road = v.route[i]
		current := &s.roads[road]
		last := r.permits[len(r.permits)-1]
		for _, other := range current.vehicles {
			o := &s.vehicles[other]
			if o.ID == v.ID || o.hasPermitAt(s, s.roads[last.from].endNode) {
				continue
			}
			room := start + o.Position - o.Length + o.Speed*o.Speed/(2*brakeDeceleration)
			return r, room >= needed && s.allGreen(r.permits)
		}
		if i == len(v.route)-1 {
			return r, s.allGreen(r.permits)
		}
		distance += current.length
		if current.junction {
			if start+current.stopLine >= needed {
				return r, s.allGreen(r.permits)
			}
			t := turn{road, v.route[i+1]}
			r.permits = append(r.permits, s.newPermit(v, t, stop, distance))
			needed = s.neededRoom(v, t)
			start = 0
			continue
		}
		start += current.length
		if start >= needed {
			return r, s.allGreen(r.permits)
		}
	}
}

func (s *Simulation) newPermit(v *vehicleState, t turn, stop, distance float64) permit {
	return permit{turn: t, stop: stop, until: v.travelled + distance + v.Length + clearDistance}
}

func (v *vehicleState) crosses(from int) bool {
	for _, p := range v.permits {
		if p.from == from {
			return true
		}
	}
	return false
}

func (v *vehicleState) hasPermitAt(s *Simulation, node int) bool {
	for _, p := range v.permits {
		if s.roads[p.from].endNode == node {
			return true
		}
	}
	return false
}

// neededRoom is the length of road required to leave the intersection free,
// including other vehicles already crossing to the same road.
func (s *Simulation) neededRoom(v *vehicleState, t turn) float64 {
	return s.roomFor(s.roads[t.from].endNode, t.to) + clearDistance + v.Length + v.Driver.MinGap
}

func (s *Simulation) roomFor(node, road int) float64 {
	room := 0.0
	for _, c := range s.crossing[node] {
		if c.to == road {
			room += c.room
		}
	}
	return room
}

// blocksCrossing reports whether a new vehicle would be in the way of vehicles with a permit.
func (s *Simulation) blocksCrossing(v *vehicleState) bool {
	// Vehicles behind may already have a permit for the next intersection.
	road := v.road
	for _, next := range v.route {
		if s.roads[road].junction {
			break
		}
		road = next
	}
	for _, c := range s.crossing[s.roads[road].endNode] {
		if c.from == road {
			return true
		}
	}

	// Room behind the previous intersection may be reserved.
	road = v.road
	for rear := v.Position - v.Length; rear < entryRange; {
		previous := s.roads[road].previous[0]
		room := s.roomFor(s.roads[previous].endNode, road)
		if room > 0 && rear < room+clearDistance {
			return true
		}
		if s.roads[previous].junction {
			break
		}
		road = previous
		rear += s.roads[previous].length
	}
	return false
}

func (s *Simulation) mayCross(index int, requests []request, byNode map[int][]int) bool {
	r := requests[index]
	for _, p := range r.permits {
		node := s.roads[p.from].endNode
		for _, c := range s.crossing[node] {
			if c.id != r.vehicle.ID && s.conflict(p.turn, c.turn) {
				return false
			}
		}
		for _, other := range byNode[node] {
			if other == index {
				continue
			}
			for _, q := range requests[other].permits {
				if s.roads[q.from].endNode == node && s.conflict(p.turn, q.turn) &&
					!s.goesFirst(r.vehicle, p.turn, requests[other].vehicle, q.turn) {
					return false
				}
			}
		}
	}
	return true
}

// goesFirst decides between two vehicles in conflict by long waiting, road priority,
// shorter waiting, oncoming traffic and the priority to the right.
// At traffic lights, oncoming traffic comes before road priority.
func (s *Simulation) goesFirst(a *vehicleState, turnA turn, b *vehicleState, turnB turn) bool {
	waitA, waitB := float64(a.waitingSteps)*TimeStep, float64(b.waitingSteps)*TimeStep
	longest := math.Max(waitA, waitB)
	if longest >= maxPatience && waitA != waitB {
		return waitA > waitB
	}
	roadA, roadB := &s.roads[turnA.from], &s.roads[turnB.from]
	const opposite = math.Pi / 6
	side := between(roadA.endAngle, roadB.endAngle)
	oncoming := math.Abs(side-math.Pi) <= opposite
	if roadA.Priority != roadB.Priority && !(roadA.controlled && oncoming) {
		return roadA.Priority > roadB.Priority
	}
	if longest >= equalPatience && !roadA.controlled {
		if waitA != waitB {
			return waitA > waitB
		}
		return a.ID < b.ID
	}

	if !oncoming {
		return side > math.Pi
	}
	leftA, leftB := s.turnAngle(turnA) > slightTurn, s.turnAngle(turnB) > slightTurn
	if leftA != leftB {
		return leftB
	}
	return a.ID < b.ID
}
