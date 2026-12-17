package traffic

import (
	"runtime"
	"slices"
)

// Closures hold closed roads and the routes of drivers who know about them.
type Closures struct {
	closed, shut []bool
	live         *trees
}

// Close shuts edges for new vehicles or opens them again.
func (e *Engine) Close(edges []int32, closed bool) {
	all := slices.Clone(e.closed)
	for _, edge := range edges {
		all[edge] = closed
	}
	e.updateTimes()
	e.Apply(e.findRoutes(all, runtime.NumCPU())())
}

// PlanClosures prepares a state in which only the given edges are closed. The returned function
// takes a while and may run while the simulation continues.
func (e *Engine) PlanClosures(edges []int32) func() *Closures {
	closed := make([]bool, len(e.closed))
	for _, edge := range edges {
		closed[edge] = true
	}
	// Some processors are left for the simulation.
	return e.findRoutes(closed, max(1, runtime.NumCPU()-2))
}

func (e *Engine) findRoutes(closed []bool, workers int) func() *Closures {
	s, times := e.static, slices.Clone(e.times)
	return func() *Closures {
		shut := s.leadingTo(closed)
		return &Closures{closed, shut, s.allTrees(times, shut, workers)}
	}
}

// Apply closes and opens roads. Drivers replan at once.
func (e *Engine) Apply(c *Closures) {
	e.closed, e.shut, e.live = c.closed, c.shut, c.live
	for i := range e.vehicles {
		v := &e.vehicles[i]
		if v.alive && v.move != none && e.shut[e.city.Moves[v.move].To] {
			v.informed = true
			e.chooseMove(v)
		}
	}
}

// leadingTo returns closed edges and those that lead only to them.
func (s *static) leadingTo(closed []bool) []bool {
	shut := slices.Clone(closed)
	var open []int32
	for i, c := range closed {
		if c {
			open = append(open, int32(i))
		}
	}
	for len(open) > 0 {
		edge := open[len(open)-1]
		open = open[:len(open)-1]
		for _, a := range s.arriving[s.arrivingStart[edge]:s.arrivingStart[edge+1]] {
			if shut[a.from] {
				continue
			}
			all := true
			ed := &s.city.Edges[a.from]
			for k := ed.FirstMove; k < ed.FirstMove+ed.MoveCount; k++ {
				all = all && shut[s.city.Moves[k].To]
			}
			if all {
				shut[a.from] = true
				open = append(open, a.from)
			}
		}
	}
	return shut
}
