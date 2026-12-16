// Package simulation contains the traffic engine.
// All values use metres, seconds and metres per second.
package simulation

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/network"
)

// TimeStep is the simulated duration of one step in seconds.
const TimeStep = 0.1

const (
	lookahead         = 200.0
	brakeDeceleration = 3.0
	brakeSteps        = 40
)

// Vehicle position is the distance of its front bumper from the start of its road.
type Vehicle struct {
	ID       int
	RoadID   string
	Position float64
	Speed    float64
	Length   float64
	Driver   Driver
}

type vehicleState struct {
	Vehicle
	road           int
	route          []int
	order          int
	random         *rand.Rand
	brakeStepsLeft int
}

type roadState struct {
	network.Road
	length float64
	next   []int
	// vehicles holds vehicle indexes sorted by position.
	vehicles []int
}

type Simulation struct {
	tick          uint64
	seed          uint64
	initial       []Vehicle
	roads         []roadState
	roadIndex     map[string]int
	vehicles      []vehicleState
	accelerations []float64
}

// New creates a simulation. The seed determines the turns vehicles take.
func New(roads []network.Road, vehicles []Vehicle, seed uint64) (*Simulation, error) {
	s := &Simulation{
		seed:          seed,
		initial:       slices.Clone(vehicles),
		roadIndex:     make(map[string]int, len(roads)),
		accelerations: make([]float64, len(vehicles)),
	}
	if err := s.addRoads(roads); err != nil {
		return nil, err
	}
	if err := s.validateVehicles(); err != nil {
		return nil, err
	}

	s.Reset()
	for i := range s.vehicles {
		if _, gap, found := s.leader(i); found && gap <= 0 {
			return nil, fmt.Errorf("vehicle %d overlaps the vehicle ahead", s.vehicles[i].ID)
		}
	}
	return s, nil
}

func (s *Simulation) addRoads(roads []network.Road) error {
	outgoing := make(map[network.NodeID][]int)
	for i, r := range roads {
		if _, exists := s.roadIndex[r.ID]; exists {
			return fmt.Errorf("duplicate road %q", r.ID)
		}
		if r.Length() <= 0 || r.SpeedLimit <= 0 {
			return fmt.Errorf("road %q needs a length and a speed limit", r.ID)
		}
		s.roadIndex[r.ID] = i
		s.roads = append(s.roads, roadState{Road: r, length: r.Length()})
		outgoing[r.From] = append(outgoing[r.From], i)
	}

	for i := range s.roads {
		r := &s.roads[i]
		if len(outgoing[r.To]) == 0 {
			return fmt.Errorf("road %q leads nowhere", r.ID)
		}
		for _, next := range outgoing[r.To] {
			if roads[next].To != r.From {
				r.next = append(r.next, next)
			}
		}
		// Vehicles turn back only when there is no other way.
		if len(r.next) == 0 {
			r.next = outgoing[r.To]
		}
	}
	return nil
}

func (s *Simulation) validateVehicles() error {
	ids := make(map[int]struct{}, len(s.initial))
	for _, v := range s.initial {
		if _, exists := ids[v.ID]; exists {
			return fmt.Errorf("duplicate vehicle %d", v.ID)
		}
		ids[v.ID] = struct{}{}

		road, exists := s.roadIndex[v.RoadID]
		if !exists {
			return fmt.Errorf("vehicle %d is on unknown road %q", v.ID, v.RoadID)
		}
		if v.Position < 0 || v.Position >= s.roads[road].length {
			return fmt.Errorf("vehicle %d is outside road %q", v.ID, v.RoadID)
		}
		if v.Speed < 0 || v.Length <= 0 || !v.Driver.valid() {
			return fmt.Errorf("vehicle %d has invalid parameters", v.ID)
		}
	}
	return nil
}

// Reset restores the initial state.
func (s *Simulation) Reset() {
	s.tick = 0
	s.vehicles = make([]vehicleState, len(s.initial))
	for i, v := range s.initial {
		s.vehicles[i] = vehicleState{
			Vehicle: v,
			road:    s.roadIndex[v.RoadID],
			random:  rand.New(rand.NewPCG(s.seed, uint64(v.ID))),
		}
		s.extendRoute(&s.vehicles[i])
	}
	s.sortVehicles()
}

// Step advances the simulation by TimeStep.
// All accelerations are computed before any vehicle moves.
func (s *Simulation) Step() {
	s.tick++
	for i := range s.vehicles {
		s.accelerations[i] = s.acceleration(i)
	}
	for i := range s.vehicles {
		s.move(&s.vehicles[i], s.accelerations[i])
	}
	s.sortVehicles()
}

func (s *Simulation) acceleration(i int) float64 {
	v := &s.vehicles[i]
	desiredSpeed := v.Driver.SpeedFactor * s.roads[v.road].SpeedLimit
	acceleration := v.Driver.freeAcceleration(v.Speed, desiredSpeed)
	if leader, gap, found := s.leader(i); found {
		acceleration -= v.Driver.interaction(v.Speed, gap, s.vehicles[leader].Speed)
	}
	if v.brakeStepsLeft > 0 {
		acceleration = math.Min(acceleration, -brakeDeceleration)
	}
	return acceleration
}

// leader finds the next vehicle along the route and the distance to its rear bumper.
func (s *Simulation) leader(i int) (leader int, gap float64, found bool) {
	v := &s.vehicles[i]
	road := &s.roads[v.road]
	if v.order+1 < len(road.vehicles) {
		leader = road.vehicles[v.order+1]
		ahead := &s.vehicles[leader]
		return leader, ahead.Position - ahead.Length - v.Position, true
	}

	distance := road.length - v.Position
	for _, next := range v.route {
		if distance > lookahead {
			break
		}
		road = &s.roads[next]
		if len(road.vehicles) > 0 {
			leader = road.vehicles[0]
			ahead := &s.vehicles[leader]
			return leader, distance + ahead.Position - ahead.Length, leader != i
		}
		distance += road.length
	}
	return 0, 0, false
}

func (s *Simulation) move(v *vehicleState, acceleration float64) {
	v.Speed = math.Max(0, v.Speed+acceleration*TimeStep)
	v.Position += v.Speed * TimeStep
	v.brakeStepsLeft = max(0, v.brakeStepsLeft-1)

	for v.Position >= s.roads[v.road].length {
		v.Position -= s.roads[v.road].length
		v.road = v.route[0]
		v.RoadID = s.roads[v.road].ID
		v.route = slices.Delete(v.route, 0, 1)
		s.extendRoute(v)
	}
}

// extendRoute adds random turns until the route covers the lookahead distance.
func (s *Simulation) extendRoute(v *vehicleState) {
	last := v.road
	planned := 0.0
	for _, road := range v.route {
		last = road
		planned += s.roads[road].length
	}
	for planned < lookahead {
		options := s.roads[last].next
		last = options[0]
		if len(options) > 1 {
			last = options[v.random.IntN(len(options))]
		}
		v.route = append(v.route, last)
		planned += s.roads[last].length
	}
}

// sortVehicles updates the order of vehicles on every road.
func (s *Simulation) sortVehicles() {
	for i := range s.roads {
		s.roads[i].vehicles = s.roads[i].vehicles[:0]
	}
	for i := range s.vehicles {
		road := &s.roads[s.vehicles[i].road]
		road.vehicles = append(road.vehicles, i)
	}
	for _, road := range s.roads {
		slices.SortFunc(road.vehicles, func(a, b int) int {
			x, y := &s.vehicles[a], &s.vehicles[b]
			return cmp.Or(cmp.Compare(x.Position, y.Position), cmp.Compare(x.ID, y.ID))
		})
		for order, i := range road.vehicles {
			s.vehicles[i].order = order
		}
	}
}

// Brake makes a vehicle brake for a few seconds. Unknown vehicles are ignored.
func (s *Simulation) Brake(vehicleID int) {
	for i := range s.vehicles {
		if s.vehicles[i].ID == vehicleID {
			s.vehicles[i].brakeStepsLeft = brakeSteps
		}
	}
}

// Time returns the simulated time in seconds.
func (s *Simulation) Time() float64 {
	return float64(s.tick) * TimeStep
}

// Roads returns a copy of the roads.
func (s *Simulation) Roads() []network.Road {
	roads := make([]network.Road, len(s.roads))
	for i, r := range s.roads {
		roads[i] = r.Road
	}
	return roads
}

// Vehicles returns a copy of the current vehicles.
func (s *Simulation) Vehicles() []Vehicle {
	vehicles := make([]Vehicle, len(s.vehicles))
	for i, v := range s.vehicles {
		vehicles[i] = v.Vehicle
	}
	return vehicles
}
