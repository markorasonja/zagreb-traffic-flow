// Package traffic simulates individual vehicles on the roads of a whole city.
//
// Vehicles follow each other with the Intelligent Driver Model. Junctions are simplified:
// vehicles obey lights, priority and pedestrians, and enter only when there is room behind.
package traffic

import (
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

const (
	// TimeStep is the simulated duration of one step in seconds.
	TimeStep = 0.5

	yellowTime = 3.0
	clearTime  = 2.0

	// Drivers look for another way after this time without room ahead,
	// and leave the road after standing still for much longer.
	detourTime = 60.0
	// Drivers who cannot reach their lane miss the turn after this time.
	missTime    = 12.0
	abandonTime = 900.0
)

// arrival is a move in the form needed to search for routes.
type arrival struct {
	from int32
	// time includes waiting for others in seconds.
	time float32
	step uint8
}

// static data is shared between copies of an engine.
type static struct {
	city *city.City
	// firstLane is the index of the first lane of every edge.
	firstLane []int32
	laneCount int
	// arriving lists moves into every edge.
	arrivingStart []int32
	arriving      []arrival
	// firstCrossing is the index of the first crossing of every edge.
	firstCrossing []int32
	crossingCount int
	// boxes hold the smallest and largest coordinates of every edge with room for turns.
	boxes     [][4]float32
	signal    []bool
	offset    []float32
	mainShare []float32
	laneShift []int8
	// conflict marks moves that cross or meet others.
	conflict []bool
	// leftPhase marks phases that end with a protected left turn.
	leftPhase [][2]bool
	// large junctions have longer cycles.
	large  []bool
	trips  *tripModel
	habits [habitCount]*trees
	// freeTime and moveTime are travel times without traffic in seconds.
	freeTime, moveTime []float32
}

// Engine holds the state of one simulation.
type Engine struct {
	*static
	settings Settings
	weather  condition
	start    float64
	tick     int64
	// Independent random streams keep demand equal in compared simulations.
	demand, walkers, luck rand.PCG
	nextID                uint32

	vehicles []vehicle
	free     []int32
	// head is the first and tail the last vehicle of every lane.
	head, tail []int32
	waiting    []request

	occupied []float32
	closed   []bool
	// shut also includes roads that lead only to closed ones.
	shut []bool

	times []float32
	live  *trees
	// speeds and counts are sums of vehicles by edge, used while measuring.
	speeds []float32
	counts []int32

	units    []unit
	unitHead []int32
	nextRun  int

	incidents []Incident
	metrics   counters
	samples   []Sample

	workers int
	results []workResult
}

type workResult struct {
	leaving, changing []int32
	// millimetres is a whole number, so the sum does not depend on the order.
	millimetres int64
	_           [64]byte
}

// New creates an engine that starts at the given time in seconds after midnight.
// Habits are usual travel times by edge, or nil if they are not known.
func New(c *city.City, habits []float32, settings Settings, start float64, seed uint64) *Engine {
	e := &Engine{static: newStatic(c, habits), workers: runtime.NumCPU()}
	e.Restart(settings, start, seed)
	return e
}

func newStatic(c *city.City, habits []float32) *static {
	s := &static{city: c}
	for i := range c.Edges {
		edge := &c.Edges[i]
		s.firstLane = append(s.firstLane, int32(s.laneCount))
		s.laneCount += int(edge.Lanes)
		s.firstCrossing = append(s.firstCrossing, int32(s.crossingCount))
		s.crossingCount += len(edge.Crossings)
		time := edge.Length / edge.Speed
		if c.Junctions[edge.To].Signal {
			time += 12
		}
		s.freeTime = append(s.freeTime, time)
		const margin = 100
		box := [4]float32{math.MaxFloat32, math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
		for _, p := range edge.Points {
			box = [4]float32{min(box[0], p.X-margin), min(box[1], p.Y-margin), max(box[2], p.X+margin), max(box[3], p.Y+margin)}
		}
		s.boxes = append(s.boxes, box)
	}
	counts := make([]int32, len(c.Edges)+1)
	for i := range c.Moves {
		counts[c.Moves[i].To+1]++
	}
	for i := 1; i < len(counts); i++ {
		counts[i] += counts[i-1]
	}
	s.arrivingStart = slices.Clone(counts)
	s.arriving = make([]arrival, len(c.Moves))
	for i := range c.Moves {
		m := &c.Moves[i]
		time := m.Length / m.Speed
		if len(m.Yields) > 0 {
			time += 2
		}
		s.moveTime = append(s.moveTime, time)
		s.arriving[counts[m.To]] = arrival{m.From, time, uint8(int32(i) - c.Edges[m.From].FirstMove)}
		counts[m.To]++
	}
	for _, j := range c.Junctions {
		s.signal = append(s.signal, j.Signal)
		// Lights along a street turn green one after another from west to east.
		s.offset = append(s.offset, (j.Center.X+j.Center.Y*0.3)/12)
		s.mainShare = append(s.mainShare, 0.5)
	}
	s.leftPhase = make([][2]bool, len(c.Junctions))
	s.large = make([]bool, len(c.Junctions))
	for i := range c.Edges {
		edge := &c.Edges[i]
		if edge.Lanes < 2 || !s.signal[edge.To] {
			continue
		}
		if edge.Lanes >= 3 {
			s.large[edge.To] = true
		}
		for _, m := range c.Moves[edge.FirstMove : edge.FirstMove+edge.MoveCount] {
			if m.Angle > 0.6 && len(m.Yields) > 0 {
				s.leftPhase[edge.To][edge.Phase&1] = true
			}
		}
	}
	weight := make([][2]float64, len(c.Junctions))
	for i := range c.Edges {
		edge := &c.Edges[i]
		w := &weight[edge.To][edge.Phase&1]
		*w = math.Max(*w, float64(edge.Lanes)+float64(edge.Class)*0.4)
	}
	for i, w := range weight {
		if w[0]+w[1] > 0 {
			s.mainShare[i] = float32(math.Max(0.35, math.Min(0.78, w[0]/(w[0]+w[1]))))
		}
	}
	s.laneShift = laneShifts(c)
	s.conflict = make([]bool, len(c.Moves))
	for i := range c.Moves {
		for _, y := range c.Moves[i].Yields {
			s.conflict[i], s.conflict[y] = true, true
		}
	}
	s.trips = newTripModel(c)
	s.setDistances()
	s.habits = s.newHabits(habits)
	return s
}

// Restart clears the roads.
func (e *Engine) Restart(settings Settings, start float64, seed uint64) {
	settings = settings.Limited()
	*e = Engine{
		static: e.static, workers: e.workers,
		settings: settings, weather: conditions[settings.Weather],
		start:  start,
		demand: *rand.NewPCG(seed, 1), walkers: *rand.NewPCG(seed, 2), luck: *rand.NewPCG(seed, 3),
		head: filled(e.laneCount), tail: filled(e.laneCount),
		occupied: make([]float32, e.crossingCount),
		closed:   make([]bool, len(e.city.Edges)),
		shut:     make([]bool, len(e.city.Edges)),
		times:    slices.Clone(e.freeTime),
		speeds:   make([]float32, len(e.city.Edges)),
		counts:   make([]int32, len(e.city.Edges)),
		unitHead: filled(len(e.city.Edges)),
		results:  make([]workResult, e.workers),
	}
	e.live = e.habits[0].clone()
	e.metrics = newCounters(len(e.city.Bridges))
	for e.nextRun < len(e.city.Runs) && float64(e.city.Runs[e.nextRun].Departures[0]) < start-3000 {
		e.nextRun++
	}
}

func filled(n int) []int32 {
	values := make([]int32, n)
	for i := range values {
		values[i] = none
	}
	return values
}

// Clone copies the state, so both engines continue from the same moment.
func (e *Engine) Clone() *Engine {
	c := *e
	c.vehicles = slices.Clone(e.vehicles)
	c.free = slices.Clone(e.free)
	c.head, c.tail = slices.Clone(e.head), slices.Clone(e.tail)
	c.waiting = slices.Clone(e.waiting)
	c.occupied = slices.Clone(e.occupied)
	c.closed, c.shut = slices.Clone(e.closed), slices.Clone(e.shut)
	c.times = slices.Clone(e.times)
	c.speeds, c.counts = slices.Clone(e.speeds), slices.Clone(e.counts)
	c.live = e.live.clone()
	c.units = slices.Clone(e.units)
	c.unitHead = slices.Clone(e.unitHead)
	c.incidents = slices.Clone(e.incidents)
	c.metrics = e.metrics.clone()
	c.samples = slices.Clone(e.samples)
	c.results = make([]workResult, e.workers)
	return &c
}

// SetWorkers limits the number of goroutines used for one step.
func (e *Engine) SetWorkers(n int) {
	e.workers = max(1, n)
	e.results = make([]workResult, e.workers)
}

func (e *Engine) SetSettings(s Settings) {
	e.settings = s.Limited()
	e.weather = conditions[e.settings.Weather]
	if !e.settings.Transit {
		e.units = e.units[:0]
		e.placeUnits()
	}
}

// Time returns seconds after midnight of the first day.
func (e *Engine) Time() float64 {
	return e.start + float64(e.tick)*TimeStep
}

// Step advances the simulation by TimeStep.
func (e *Engine) Step() {
	e.tick++
	now := e.Time()
	e.updateCrossings(now)
	e.addTrips(now)
	for i := range e.results {
		e.results[i].leaving, e.results[i].changing = e.results[i].leaving[:0], e.results[i].changing[:0]
	}
	e.parallel(len(e.vehicles), e.plan)
	e.parallel(len(e.vehicles), e.drive)
	millimetres := int64(0)
	for i := range e.results {
		millimetres += e.results[i].millimetres
		for _, v := range e.results[i].changing {
			e.changeLane(v)
		}
	}
	for i := range e.results {
		for _, v := range e.results[i].leaving {
			e.leaveEdge(v, now)
		}
	}
	distance := float64(millimetres) / 1000
	e.updateIncidents(now, distance)
	e.moveUnits(now)
	if e.tick%int64(timesInterval/TimeStep) == 0 {
		e.updateTimes()
	}
	e.refreshRoutes()
	e.updateMetrics(now, distance)
}

// parallel splits work between workers. The result does not depend on their number.
func (e *Engine) parallel(n int, work func(from, to int, result *workResult)) {
	for i := range e.results {
		e.results[i].millimetres = 0
	}
	if e.workers == 1 || n < 500 {
		work(0, n, &e.results[0])
		return
	}
	var group sync.WaitGroup
	for w := range e.workers {
		from, to := n*w/e.workers, n*(w+1)/e.workers
		group.Add(1)
		go func() {
			defer group.Done()
			work(from, to, &e.results[w])
		}()
	}
	group.Wait()
}

func (e *Engine) remove(i int32) {
	e.unlink(i)
	e.vehicles[i].alive = false
	e.free = append(e.free, i)
}

// add places a vehicle on the road. The caller has checked that there is room.
func (e *Engine) add(v vehicle, ahead, behind int32) int32 {
	v.alive = true
	v.id = e.nextID
	e.nextID++
	var i int32
	if n := len(e.free); n > 0 {
		i = e.free[n-1]
		e.free = e.free[:n-1]
		e.vehicles[i] = v
	} else {
		i = int32(len(e.vehicles))
		e.vehicles = append(e.vehicles, v)
	}
	e.link(i, ahead, behind)
	e.chooseMove(&e.vehicles[i])
	return i
}
