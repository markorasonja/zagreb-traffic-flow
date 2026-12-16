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
	slowdownRange     = 80.0
	slowdownRate      = 1.5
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

	travelled    float64
	permits      []permit
	waitingSteps int

	// Vehicles on a trip leave at the end position of their last road.
	// Other vehicles take random turns.
	trip bool
	end  float64
	// created is the time when the trip was due to start.
	created  float64
	freeTime float64
}

type roadState struct {
	network.Road
	length   float64
	next     []int
	previous []int
	// vehicles holds vehicle indexes sorted by position.
	vehicles []int

	startAngle float64
	endAngle   float64
	startNode  int
	endNode    int
	// junction is set when vehicles at the end of the road can be in conflict.
	junction bool
	stopLine float64
	// controlled is set when the junction has traffic lights.
	controlled bool
	phase      int
}

type Simulation struct {
	tick          uint64
	seed          uint64
	initial       []Vehicle
	roads         []roadState
	roadIndex     map[string]int
	vehicles      []vehicleState
	accelerations []float64
	// crossing holds the permits in use at every node.
	crossing [][]crossingVehicle

	demand    Demand
	generator *generator
	waiting   []vehicleState
	arrived   int

	recentTrips []completedTrip
	samples     []Sample
}

// New creates a simulation. The seed determines trips and random turns.
func New(roads []network.Road, vehicles []Vehicle, demand Demand, seed uint64) (*Simulation, error) {
	s := &Simulation{
		seed:      seed,
		initial:   slices.Clone(vehicles),
		roadIndex: make(map[string]int, len(roads)),
		demand:    demand,
	}
	if err := s.addRoads(roads); err != nil {
		return nil, err
	}
	if err := s.validateVehicles(); err != nil {
		return nil, err
	}
	if err := s.validateDemand(); err != nil {
		return nil, err
	}

	s.Reset()
	for i := range s.vehicles {
		if _, gap, found := s.leader(&s.vehicles[i], s.vehicles[i].order+1); found && gap <= 0 {
			return nil, fmt.Errorf("vehicle %d overlaps the vehicle ahead", s.vehicles[i].ID)
		}
	}
	return s, nil
}

func (s *Simulation) addRoads(roads []network.Road) error {
	for i, r := range roads {
		if _, exists := s.roadIndex[r.ID]; exists {
			return fmt.Errorf("duplicate road %q", r.ID)
		}
		if r.Length() <= 0 || r.SpeedLimit <= 0 {
			return fmt.Errorf("road %q needs a length and a speed limit", r.ID)
		}
		s.roadIndex[r.ID] = i
		s.roads = append(s.roads, roadState{Road: r, length: r.Length()})
	}

	for i, turns := range network.Turns(roads) {
		if len(turns) == 0 {
			return fmt.Errorf("road %q leads nowhere", roads[i].ID)
		}
		s.roads[i].next = turns
		for _, next := range turns {
			s.roads[next].previous = append(s.roads[next].previous, i)
		}
	}
	s.addJunctions()
	s.addSignals()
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

	s.waiting = nil
	s.arrived = 0
	s.recentTrips = nil
	s.samples = nil
	s.generator = nil
	if s.demand.VehiclesPerHour > 0 {
		s.generator = s.newGenerator()
	}
}

// Step advances the simulation by TimeStep.
// All accelerations are computed before any vehicle moves.
func (s *Simulation) Step() {
	s.tick++
	s.grantPermits()
	s.accelerations = s.accelerations[:0]
	for i := range s.vehicles {
		s.accelerations = append(s.accelerations, s.acceleration(&s.vehicles[i]))
	}
	for i := range s.vehicles {
		s.move(&s.vehicles[i], s.accelerations[i])
	}
	s.removeArrived()
	s.sortVehicles()
	s.addTrips()
	s.updateMetrics()
}

func (s *Simulation) acceleration(v *vehicleState) float64 {
	interaction := 0.0
	if leader, gap, found := s.leader(v, v.order+1); found {
		interaction = v.Driver.interaction(v.Speed, gap, s.vehicles[leader].Speed)
	}
	if _, distance, found := s.nextStop(v); found {
		interaction = math.Max(interaction, v.Driver.interaction(v.Speed, distance+v.Driver.MinGap, 0))
	}
	acceleration := v.Driver.freeAcceleration(v.Speed, s.desiredSpeed(v, v.road)) - interaction
	if required := s.requiredBraking(v); required > slowdownRate {
		acceleration = math.Min(acceleration, -required)
	} else if required > slowdownRate/2 {
		acceleration = math.Min(acceleration, 0)
	}
	if v.brakeStepsLeft > 0 {
		acceleration = math.Min(acceleration, -brakeDeceleration)
	}
	return acceleration
}

// requiredBraking returns the deceleration needed to reach the next turns
// and lower speed limits at a suitable speed.
func (s *Simulation) requiredBraking(v *vehicleState) float64 {
	required := 0.0
	road, distance := v.road, s.roads[v.road].length-v.Position
	for _, next := range v.route {
		if distance > slowdownRange {
			break
		}
		entry := math.Min(s.desiredSpeed(v, next), turnSpeed(s.turnAngle(turn{road, next})))
		if v.Speed > entry {
			braking := (v.Speed*v.Speed - entry*entry) / (2 * math.Max(distance, minEffectiveGap))
			required = math.Max(required, math.Min(braking, brakeDeceleration))
		}
		distance += s.roads[next].length
		road = next
	}
	return required
}

func (s *Simulation) desiredSpeed(v *vehicleState, road int) float64 {
	return v.Driver.SpeedFactor * s.roads[road].SpeedLimit
}

// leader finds the next vehicle along the route and the distance to its rear bumper.
// order is the place of the next vehicle on the current road.
func (s *Simulation) leader(v *vehicleState, order int) (leader int, gap float64, found bool) {
	road := &s.roads[v.road]
	if order < len(road.vehicles) {
		leader = road.vehicles[order]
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
			return leader, distance + ahead.Position - ahead.Length, ahead.ID != v.ID
		}
		distance += road.length
	}
	return 0, 0, false
}

func (s *Simulation) move(v *vehicleState, acceleration float64) {
	v.Speed = math.Max(0, v.Speed+acceleration*TimeStep)
	v.Position += v.Speed * TimeStep
	v.travelled += v.Speed * TimeStep
	v.brakeStepsLeft = max(0, v.brakeStepsLeft-1)

	for !v.hasArrived() && v.Position >= s.roads[v.road].length {
		v.Position -= s.roads[v.road].length
		v.road = v.route[0]
		v.RoadID = s.roads[v.road].ID
		v.route = slices.Delete(v.route, 0, 1)
		if !v.trip {
			s.extendRoute(v)
		}
	}
}

func (v *vehicleState) hasArrived() bool {
	return v.trip && len(v.route) == 0 && v.Position >= v.end
}

func (s *Simulation) removeArrived() {
	s.vehicles = slices.DeleteFunc(s.vehicles, func(v vehicleState) bool {
		if !v.hasArrived() {
			return false
		}
		s.arrived++
		s.recentTrips = append(s.recentTrips, completedTrip{
			time:  s.Time(),
			delay: s.Time() - v.created - v.freeTime,
		})
		return true
	})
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

// Brake makes the vehicle that has been driving the longest brake for a few seconds.
func (s *Simulation) Brake() {
	if len(s.vehicles) > 0 {
		s.vehicles[0].brakeStepsLeft = brakeSteps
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

// Waiting returns the number of vehicles that have no room to enter yet.
func (s *Simulation) Waiting() int {
	return len(s.waiting)
}

// Arrived returns the number of completed trips.
func (s *Simulation) Arrived() int {
	return s.arrived
}
