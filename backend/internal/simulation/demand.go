package simulation

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sort"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/routing"
)

// entryRange is the distance in which approaching vehicles can delay an entry.
const entryRange = 50.0

// Demand describes trips between random roads. Longer roads are chosen more often.
// A rate of zero disables trips.
type Demand struct {
	VehiclesPerHour float64
	VehicleLength   float64
	NewDriver       func(*rand.Rand) Driver
}

// place is the part of a road where trips can start and end.
type place struct {
	road  int
	start float64
	size  float64
}

// generator creates trips independently of the traffic on the roads.
type generator struct {
	Demand
	router   *routing.Router
	random   *rand.Rand
	places   []place
	ends     []float64
	nextTime float64
	nextID   int
}

func (s *Simulation) validateDemand() error {
	d := s.demand
	if d.VehiclesPerHour < 0 {
		return errors.New("demand must not be negative")
	}
	if d.VehiclesPerHour == 0 {
		return nil
	}
	if d.VehicleLength <= 0 || d.NewDriver == nil {
		return errors.New("demand needs a vehicle length and drivers")
	}
	if len(s.places()) < 2 {
		return errors.New("demand needs at least two roads long enough for trips")
	}
	if len(s.initial) > 0 {
		return errors.New("demand cannot be combined with initial vehicles")
	}
	for from := range s.roads {
		if count := s.reachable(from); count < len(s.roads) {
			return fmt.Errorf("road %q reaches only %d of %d roads", s.roads[from].ID, count, len(s.roads))
		}
	}
	return nil
}

func (s *Simulation) reachable(from int) int {
	visited := make([]bool, len(s.roads))
	visited[from] = true
	open := []int{from}
	for count := 0; ; count++ {
		if len(open) == 0 {
			return count
		}
		road := open[len(open)-1]
		open = open[:len(open)-1]
		for _, next := range s.roads[road].next {
			if !visited[next] {
				visited[next] = true
				open = append(open, next)
			}
		}
	}
}

func (s *Simulation) newGenerator() *generator {
	g := &generator{Demand: s.demand, random: rand.New(rand.NewPCG(s.seed, 0)), nextID: 1}
	next := make([][]int, len(s.roads))
	costs := make([]float64, len(s.roads))
	total := 0.0
	for i, r := range s.roads {
		next[i] = r.next
		costs[i] = r.length / r.SpeedLimit
	}
	g.places = s.places()
	for _, p := range g.places {
		total += p.size
		g.ends = append(g.ends, total)
	}
	g.router = routing.New(next, costs)
	g.scheduleNext()
	return g
}

// scheduleNext uses exponential intervals, which makes arrivals a Poisson process.
func (g *generator) scheduleNext() {
	g.nextTime += g.random.ExpFloat64() * 3600 / g.VehiclesPerHour
}

func (g *generator) place() (road int, position float64) {
	p := g.places[sort.SearchFloat64s(g.ends, g.random.Float64()*g.ends[len(g.ends)-1])]
	return p.road, p.start + g.random.Float64()*p.size
}

// places keeps trips away from intersections.
func (s *Simulation) places() []place {
	var places []place
	for i, r := range s.roads {
		start := s.demand.VehicleLength + clearDistance
		if size := r.length - stopDistance - start; size > 0 {
			places = append(places, place{road: i, start: start, size: size})
		}
	}
	return places
}

func (g *generator) next() vehicleState {
	from, start := g.place()
	to, end := g.place()
	for to == from {
		to, end = g.place()
	}
	v := vehicleState{
		Vehicle: Vehicle{
			ID:       g.nextID,
			Position: start,
			Length:   g.VehicleLength,
			Driver:   g.NewDriver(g.random),
		},
		road:  from,
		route: g.router.Route(from, to),
		trip:  true,
		end:   end,
	}
	g.nextID++
	g.scheduleNext()
	return v
}

// addTrips creates due trips and lets waiting vehicles enter where there is room.
func (s *Simulation) addTrips() {
	if s.generator == nil {
		return
	}
	for s.generator.nextTime <= s.Time() {
		created := s.generator.nextTime
		v := s.generator.next()
		v.created = created
		v.freeTime = s.freeTime(&v)
		v.RoadID = s.roads[v.road].ID
		s.waiting = append(s.waiting, v)
	}
	s.waiting = slices.DeleteFunc(s.waiting, s.enter)
}

func (s *Simulation) enter(v vehicleState) bool {
	road := &s.roads[v.road]
	v.order = sort.Search(len(road.vehicles), func(i int) bool {
		return s.vehicles[road.vehicles[i]].Position > v.Position
	})
	if _, gap, found := s.leader(&v, v.order); found && gap < v.Driver.MinGap {
		return false
	}
	if s.blocksCrossing(&v) {
		return false
	}
	if v.order > 0 {
		if !canStopBehind(&s.vehicles[road.vehicles[v.order-1]], &v, v.Position) {
			return false
		}
	} else if !s.clearBefore(v.road, &v, v.Position) {
		return false
	}

	s.vehicles = append(s.vehicles, v)
	road.vehicles = slices.Insert(road.vehicles, v.order, len(s.vehicles)-1)
	for i := v.order; i < len(road.vehicles); i++ {
		s.vehicles[road.vehicles[i]].order = i
	}
	return true
}

// clearBefore checks vehicles approaching the start of a road.
// The distance is measured from the start of the road to the entering vehicle.
func (s *Simulation) clearBefore(road int, entering *vehicleState, distance float64) bool {
	if distance > entryRange {
		return true
	}
	for _, previous := range s.roads[road].previous {
		r := &s.roads[previous]
		if len(r.vehicles) > 0 {
			nearest := &s.vehicles[r.vehicles[len(r.vehicles)-1]]
			if !canStopBehind(nearest, entering, r.length+distance) {
				return false
			}
		} else if !s.clearBefore(previous, entering, r.length+distance) {
			return false
		}
	}
	return true
}

// canStopBehind reports whether a vehicle can brake before one entering at the
// given position, measured from the start of the follower's road.
func canStopBehind(follower, entering *vehicleState, position float64) bool {
	gap := position - entering.Length - follower.Position
	braking := follower.Speed * follower.Speed / (2 * brakeDeceleration)
	return gap >= follower.Driver.MinGap+braking
}
