package traffic

import (
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync"
)

const (
	habitCount  = 3
	unreachable = uint8(255)

	timesInterval = 10.0
	// Live routes to all destinations are renewed within this time.
	routesInterval = 300.0
)

// trees hold the next move from every edge towards every destination.
type trees struct {
	edges int
	steps [][]uint8
}

func newTrees(destinations, edges int) *trees {
	t := &trees{edges: edges, steps: make([][]uint8, destinations)}
	for i := range t.steps {
		t.steps[i] = make([]uint8, edges)
	}
	return t
}

// clone shares trees, as they are replaced and never changed.
func (t *trees) clone() *trees {
	return &trees{edges: t.edges, steps: slices.Clone(t.steps)}
}

func (t *trees) step(destination, edge int32) uint8 {
	return t.steps[destination][edge]
}

func (t *trees) reaches(destination, edge int32) bool {
	return t.steps[destination][edge] != unreachable
}

// search holds edges to visit in groups of similar cost, which is faster than keeping them sorted.
// Edges within a group are visited again if a shorter way to them is found.
type search struct {
	cost    []float32
	first   [costGroups]int32
	entries []entry
}

type entry struct {
	cost float32
	edge int32
	// next is the following entry of the same group.
	next int32
}

const (
	costGroups = 4096
	// groupWidth is in seconds. The last group holds everything above.
	groupWidth = 2
)

func (s *search) push(cost float32, edge int32) {
	group := min(int(cost/groupWidth), costGroups-1)
	s.entries = append(s.entries, entry{cost, edge, s.first[group]})
	s.first[group] = int32(len(s.entries) - 1)
}

var searches = sync.Pool{New: func() any {
	s := &search{}
	for i := range s.first {
		s.first[i] = none
	}
	return s
}}

// tree finds the fastest way to a destination from every edge with a variant of Dijkstra's algorithm.
// Costs, when not nil, receives the time from the end of every edge.
func (s *static) tree(destination int32, times []float32, shut []bool, costs []float32) []uint8 {
	work := searches.Get().(*search)
	defer searches.Put(work)
	if len(work.cost) != len(times) {
		work.cost = make([]float32, len(times))
	}
	infinite := float32(math.Inf(1))
	for i := range work.cost {
		work.cost[i] = infinite
	}
	steps := make([]uint8, len(times))
	for i := range steps {
		steps[i] = unreachable
	}
	target := s.trips.targets[destination].edge
	work.entries = work.entries[:0]
	work.cost[target] = 0
	work.push(0, target)
	for group := range work.first {
		for work.first[group] != none {
			at := work.entries[work.first[group]]
			work.first[group] = at.next
			if at.cost > work.cost[at.edge] || shut != nil && shut[at.edge] {
				continue
			}
			through := at.cost + times[at.edge]
			if at.edge == target {
				through = times[at.edge] * 0.5
			}
			for _, a := range s.arriving[s.arrivingStart[at.edge]:s.arrivingStart[at.edge+1]] {
				if cost := through + a.time; cost < work.cost[a.from] && a.from != target {
					work.cost[a.from] = cost
					steps[a.from] = a.step
					work.push(cost, a.from)
				}
			}
		}
	}
	if costs != nil {
		copy(costs, work.cost)
	}
	// The destination itself counts as reached.
	steps[target] = 0
	return steps
}

func (s *static) allTrees(times []float32, shut []bool, workers int) *trees {
	t := &trees{edges: len(times), steps: make([][]uint8, len(s.trips.targets))}
	eachParallel(workers, len(t.steps), func(i int) {
		t.steps[i] = s.tree(int32(i), times, shut, nil)
	})
	return t
}

// newHabits prepares routes that drivers know from experience.
func (s *static) newHabits(times []float32) [habitCount]*trees {
	if len(times) != len(s.freeTime) {
		times = s.freeTime
	}
	var habits [habitCount]*trees
	for i := range habits {
		// People judge roads differently.
		r := rand.New(rand.NewPCG(uint64(i), 7))
		judged := make([]float32, len(times))
		for e := range judged {
			judged[e] = times[e] * float32(math.Exp(r.NormFloat64()*0.15))
		}
		habits[i] = s.allTrees(judged, nil, runtime.NumCPU())
	}
	return habits
}

// updateTimes measures current travel times.
func (e *Engine) updateTimes() {
	const smoothing = 0.1
	e.measureSpeeds()
	for i := range e.times {
		edge := &e.city.Edges[i]
		time := e.freeTime[i]
		if n := e.counts[i]; n > 0 {
			time = max(time, edge.Length/max(e.speeds[i]/float32(n), 0.5))
		}
		e.times[i] += (time - e.times[i]) * smoothing
	}
}

func (e *Engine) measureSpeeds() {
	clear(e.speeds)
	clear(e.counts)
	for i := range e.vehicles {
		if v := &e.vehicles[i]; v.alive {
			e.speeds[v.edge] += v.speed
			e.counts[v.edge]++
		}
	}
}

// refreshRoutes renews some live routes from time to time.
func (e *Engine) refreshRoutes() {
	const batch = 20
	if e.tick%batch != 0 {
		return
	}
	n := len(e.live.steps)
	batches := int64(routesInterval / TimeStep / batch)
	k := e.tick / batch % batches
	from, to := int(int64(n)*k/batches), int(int64(n)*(k+1)/batches)
	eachParallel(e.workers, to-from, func(i int) {
		e.live.steps[from+i] = e.tree(int32(from+i), e.times, e.shut, nil)
	})
}
