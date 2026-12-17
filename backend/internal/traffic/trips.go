package traffic

import (
	"math"
	"math/rand/v2"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

// Demand from the Master plan of the transport system of the City of Zagreb and its region (2020).
const (
	tripsPerPerson  = 1.84
	driverShare     = 0.3791
	transitShare    = 0.1464 + 0.2252 + 0.0111
	insideCityShare = 0.72
	vanShare        = 0.075
	truckShare      = 0.046
)

// Assumptions that could not be taken from data.
const (
	// Passengers who drive when trams and buses do not run.
	strikeDrivers = 0.25
	// Trips that neither start nor end at home.
	betweenActivities = 0.2
	// Incoming traffic that only passes through.
	motorwayThrough, roadThrough = 0.4, 0.08
	// Incoming drivers who live in the city.
	returningResidents = 0.3
	// Mean of the travel time decay in seconds.
	travelDecay = 420.0
)

type target struct {
	edge     int32
	position float32
}

// choice picks items with fixed probabilities.
type choice []float64

func newChoice(weights []float64) choice {
	c := make(choice, len(weights))
	sum := 0.0
	for i, w := range weights {
		sum += w
		c[i] = sum
	}
	return c
}

func (c choice) pick(r *rand.Rand) int {
	value := r.Float64() * c[len(c)-1]
	return min(sort.SearchFloat64s(c, value), len(c)-1)
}

// tripModel describes where trips start and end.
type tripModel struct {
	targets []target
	// Places and destinations of every zone, weighted by residents and by visitors.
	places                   [][]int32
	startHome, startActivity []choice
	destinations             [][]int32
	endHome, endActivity     []choice

	residents choice
	// visits holds activity zones for residents of every zone.
	visits []choice
	// Zones for visitors and residents who arrive through every entrance.
	arrivals, returns []choice
	through           []choice
	people            float64
}

func newTripModel(c *city.City) *tripModel {
	t := &tripModel{}
	for _, d := range c.Destinations {
		t.targets = append(t.targets, target{d.Edge, d.Position})
	}
	for _, e := range c.Entrances {
		t.targets = append(t.targets, target{e.Out, c.Edges[e.Out].Length - 2})
	}
	n := len(c.Zones)
	t.places, t.destinations = make([][]int32, n), make([][]int32, n)
	for i, p := range c.Places {
		t.places[p.Zone] = append(t.places[p.Zone], int32(i))
	}
	for i, d := range c.Destinations {
		t.destinations[d.Zone] = append(t.destinations[d.Zone], int32(i))
	}
	for z := range c.Zones {
		var homes, activities, endHomes, endActivities []float64
		for _, p := range t.places[z] {
			homes = append(homes, float64(c.Places[p].Homes))
			activities = append(activities, float64(c.Places[p].Activities))
		}
		for _, d := range t.destinations[z] {
			endHomes = append(endHomes, float64(c.Destinations[d].Homes))
			endActivities = append(endActivities, float64(c.Destinations[d].Activities))
		}
		t.startHome = append(t.startHome, newChoice(homes))
		t.startActivity = append(t.startActivity, newChoice(activities))
		t.endHome = append(t.endHome, newChoice(endHomes))
		t.endActivity = append(t.endActivity, newChoice(endActivities))
	}
	return t
}

// setDistances spreads trips between zones. Nearer zones are chosen more often.
func (s *static) setDistances() {
	t, c := s.trips, s.city
	n := len(c.Zones)
	// minutes[z][x] is the free travel time to zone z from zone or entrance x.
	times := make([][]float64, n)
	eachParallel(runtime.NumCPU(), n, func(z int) {
		costs := make([]float32, len(c.Edges))
		row := make([]float64, n+len(c.Entrances))
		if len(t.destinations[z]) > 0 {
			s.tree(t.destinations[z][0], s.freeTime, nil, costs)
			for x := range n {
				if len(t.destinations[x]) > 0 {
					row[x] = float64(costs[t.targets[t.destinations[x][0]].edge])
				}
			}
			for i, e := range c.Entrances {
				row[n+i] = float64(costs[e.In])
			}
		}
		times[z] = row
	})
	spread := func(x int, decay float64, weight func(z int) float64) choice {
		weights := make([]float64, n)
		for z := range n {
			time := times[z][x]
			if z == x {
				// Trips inside a zone are often walked.
				time = 240
			}
			if w := weight(z); w > 0 && !math.IsInf(time, 1) {
				weights[z] = w * math.Exp(-time/decay)
			}
		}
		return newChoice(weights)
	}
	attraction := func(z int) float64 { return float64(c.Zones[z].Attraction) }
	people := func(z int) float64 { return float64(c.Zones[z].People) }
	var residents []float64
	for z := range n {
		residents = append(residents, people(z))
		t.people += people(z)
		t.visits = append(t.visits, spread(z, travelDecay, attraction))
	}
	t.residents = newChoice(residents)
	for i := range c.Entrances {
		t.arrivals = append(t.arrivals, spread(n+i, travelDecay*2, attraction))
		t.returns = append(t.returns, spread(n+i, travelDecay*2, people))
		weights := make([]float64, len(c.Entrances))
		for j, other := range c.Entrances {
			if i != j && other.Class >= city.Primary {
				weights[j] = float64(other.Daily)
			}
		}
		if len(c.Entrances) > 0 {
			t.through = append(t.through, newChoice(weights))
		}
	}
}

// request is a vehicle that waits for a gap to join the road.
type request struct {
	vehicle vehicle
	start   float32
}

// DailyTrips returns the expected number of vehicles on a usual day, inside the city and at entrances.
func (e *Engine) DailyTrips() (inside, entering float64) {
	share := driverShare
	if !e.settings.Transit {
		share += transitShare * strikeDrivers
	}
	inside = e.trips.people * tripsPerPerson * share * insideCityShare / (1 - vanShare - truckShare)
	for _, entrance := range e.city.Entrances {
		entering += float64(entrance.Daily)
	}
	return inside * e.settings.Demand, entering * e.settings.Demand
}

func poisson(r *rand.Rand, mean float64) int {
	limit, p, n := math.Exp(-mean), r.Float64(), 0
	for p > limit {
		p *= r.Float64()
		n++
	}
	return n
}

// addTrips starts new trips and lets waiting vehicles join.
func (e *Engine) addTrips(now float64) {
	r := rand.New(&e.demand)
	inside, _ := e.DailyTrips()
	perStep := atTime(&hourly, now) / 3600 * TimeStep
	away := atTime(&outward, now)

	for range poisson(r, inside*perStep) {
		e.addInsideTrip(r, away, now)
	}
	for i := range e.city.Entrances {
		for range poisson(r, float64(e.city.Entrances[i].Daily)*e.settings.Demand*perStep) {
			e.addEntranceTrip(r, i, away, now)
		}
	}

	kept := e.waiting[:0]
	for i := range e.waiting {
		q := &e.waiting[i]
		if e.closed[q.vehicle.edge] || !e.join(q) {
			kept = append(kept, *q)
		}
	}
	e.waiting = kept
}

func (e *Engine) addInsideTrip(r *rand.Rand, away, now float64) {
	t := e.trips
	home := t.residents.pick(r)
	activity := t.visits[home].pick(r)
	kind := pickKind(r)
	from, startAt := home, t.startHome
	to, endAt := activity, t.endActivity
	switch p := r.Float64(); {
	case kind != Car || p < betweenActivities:
		from, startAt = activity, t.startActivity
		to = t.visits[activity].pick(r)
	case r.Float64() >= away:
		from, startAt = activity, t.startActivity
		to, endAt = home, t.endHome
	}
	place := e.city.Places[t.places[from][startAt[from].pick(r)]]
	destination := t.destinations[to][endAt[to].pick(r)]
	position := float32(r.Float64()*0.8+0.1) * e.city.Edges[place.Edge].Length
	e.request(r, kind, place.Edge, position, destination, now)
}

func (e *Engine) addEntranceTrip(r *rand.Rand, entrance int, away, now float64) {
	t := e.trips
	in := e.city.Entrances[entrance]
	kind := pickKind(r)
	outside := func(i int) int32 { return int32(len(e.city.Destinations) + i) }

	share := roadThrough
	if in.Class == city.Motorway {
		share = motorwayThrough
	}
	// A through trip passes two entrances, so it is started by either of them.
	if p := r.Float64(); p < share {
		if r.Float64() < 0.5 {
			e.request(r, kind, in.In, 1, outside(t.through[entrance].pick(r)), now)
		}
		return
	}
	resident := kind == Car && r.Float64() < returningResidents
	incoming := r.Float64() < away
	if resident {
		incoming = !incoming
	}
	// Many trips are not tied to rush hours.
	if r.Float64() < 0.4 {
		incoming = r.Float64() < 0.5
	}
	zones, start, end := t.arrivals[entrance], t.startActivity, t.endActivity
	if resident {
		zones, start, end = t.returns[entrance], t.startHome, t.endHome
	}
	zone := zones.pick(r)
	if incoming {
		e.request(r, kind, in.In, 1, t.destinations[zone][end[zone].pick(r)], now)
		return
	}
	place := e.city.Places[t.places[zone][start[zone].pick(r)]]
	e.request(r, kind, place.Edge, e.city.Edges[place.Edge].Length*float32(r.Float64()*0.8+0.1), outside(entrance), now)
}

func pickKind(r *rand.Rand) Kind {
	switch p := r.Float64(); {
	case p < truckShare:
		return Truck
	case p < truckShare+vanShare:
		return Van
	}
	return Car
}

func (e *Engine) request(r *rand.Rand, kind Kind, edge int32, position float32, destination int32, now float64) {
	v := vehicle{
		kind: kind, edge: edge, position: position, destination: destination,
		length: kinds[kind].length, driver: newDriver(r, kind), created: float32(now),
		informed: r.Float64() < e.settings.Informed, habit: uint8(r.IntN(habitCount)), came: none, move: none,
	}
	if kind == Car {
		v.length += float32(r.Float64()-0.5) * 0.9
	}
	if e.trips.targets[destination].edge == edge {
		return
	}
	e.metrics.started++
	e.waiting = append(e.waiting, request{vehicle: v, start: float32(now)})
}

// join places a waiting vehicle in a gap.
func (e *Engine) join(q *request) bool {
	v := q.vehicle
	edge := &e.city.Edges[v.edge]
	entering := v.position <= 1
	first, last := uint8(0), edge.Lanes-1
	if !entering {
		// Vehicles leave parking places and yards on the right.
		first = last
	}
	for u := e.unitHead[v.edge]; u != none; u = e.units[u].next {
		if t := &e.units[u]; t.shared && t.edgePosition > v.position-8 && t.edgePosition-t.length < v.position+4 {
			return false
		}
	}
	for lane := first; lane <= last; lane++ {
		ahead, behind := none, e.tail[e.firstLane[v.edge]+int32(lane)]
		if !entering {
			ahead, behind = e.neighbours(e.firstLane[v.edge]+int32(lane), v.position)
		} else {
			ahead, behind = behind, none
		}
		if ahead != none {
			a := &e.vehicles[ahead]
			if a.position-a.length-v.position < minGap+2 {
				continue
			}
			v.speed = a.speed
		} else {
			v.speed = edge.Speed
		}
		if behind != none {
			b := &e.vehicles[behind]
			if v.position-v.length-b.position < minGap+b.speed*1.5 {
				continue
			}
		}
		if !entering {
			v.speed = 1
		}
		v.lane = lane
		e.add(v, ahead, behind)
		return true
	}
	return false
}

// eachParallel calls work for every index on several goroutines.
func eachParallel(workers, n int, work func(i int)) {
	var next atomic.Int64
	var group sync.WaitGroup
	for range min(workers, n) {
		group.Add(1)
		go func() {
			defer group.Done()
			for {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				work(i)
			}
		}()
	}
	group.Wait()
}
