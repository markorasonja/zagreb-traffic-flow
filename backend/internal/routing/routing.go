// Package routing finds the cheapest way through a road network.
package routing

import (
	"container/heap"
	"math"
	"slices"
)

// Router searches from road to road, so allowed turns are respected.
type Router struct {
	next  [][]int
	costs []float64
}

// New creates a router. next lists the roads reachable from each road
// and costs holds the cost of driving along each road.
func New(next [][]int, costs []float64) *Router {
	return &Router{next: next, costs: costs}
}

// Route returns the cheapest sequence of roads after from, ending with to.
// It uses Dijkstra's algorithm and returns nil when there is no way.
func (r *Router) Route(from, to int) []int {
	if from == to {
		return nil
	}

	costs := make([]float64, len(r.costs))
	previous := make([]int, len(r.costs))
	for i := range costs {
		costs[i] = math.Inf(1)
	}
	costs[from] = 0
	open := queue{{road: from}}

	for len(open) > 0 {
		current := heap.Pop(&open).(candidate)
		if current.road == to {
			return path(previous, from, to)
		}
		if current.cost > costs[current.road] {
			continue
		}
		for _, next := range r.next[current.road] {
			cost := current.cost + r.costs[next]
			if cost < costs[next] {
				costs[next] = cost
				previous[next] = current.road
				heap.Push(&open, candidate{road: next, cost: cost})
			}
		}
	}
	return nil
}

func path(previous []int, from, to int) []int {
	var roads []int
	for road := to; road != from; road = previous[road] {
		roads = append(roads, road)
	}
	slices.Reverse(roads)
	return roads
}

type candidate struct {
	road int
	cost float64
}

type queue []candidate

func (q queue) Len() int           { return len(q) }
func (q queue) Less(i, j int) bool { return q[i].cost < q[j].cost }
func (q queue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *queue) Push(x any)        { *q = append(*q, x.(candidate)) }
func (q *queue) Pop() any {
	old := *q
	last := old[len(old)-1]
	*q = old[:len(old)-1]
	return last
}
