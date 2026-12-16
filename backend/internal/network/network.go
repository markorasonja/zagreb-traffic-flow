// Package network describes roads as a directed graph.
// Coordinates and lengths are in metres, speeds in metres per second.
package network

import (
	"math"
	"slices"
)

type NodeID int64

type Point struct {
	X, Y float64
}

// Road is a one-way connection between two nodes.
type Road struct {
	ID         string
	From, To   NodeID
	Points     []Point
	SpeedLimit float64
	// Priority decides who goes first at intersections. Higher values win.
	Priority int
	// Signal is set when traffic lights control the next intersection for this road.
	Signal bool
}

func (r Road) Length() float64 {
	length := 0.0
	for i := 1; i < len(r.Points); i++ {
		a, b := r.Points[i-1], r.Points[i]
		length += math.Hypot(b.X-a.X, b.Y-a.Y)
	}
	return length
}

// Turns lists the roads a vehicle can continue to from each road.
// Vehicles turn back only when there is no other way.
func Turns(roads []Road) [][]int {
	outgoing := make(map[NodeID][]int)
	for i, r := range roads {
		outgoing[r.From] = append(outgoing[r.From], i)
	}

	turns := make([][]int, len(roads))
	for i, r := range roads {
		for _, next := range outgoing[r.To] {
			if roads[next].To != r.From {
				turns[i] = append(turns[i], next)
			}
		}
		if len(turns[i]) == 0 {
			turns[i] = outgoing[r.To]
		}
	}
	return turns
}

// LargestConnected returns the largest group of roads
// in which every road can be reached from every other road.
func LargestConnected(roads []Road) []Road {
	for {
		largest := largestComponent(Turns(roads))
		if len(largest) == len(roads) {
			return roads
		}
		// Removing roads can change the allowed turns, so the result is checked again.
		connected := make([]Road, 0, len(largest))
		for _, i := range largest {
			connected = append(connected, roads[i])
		}
		roads = connected
	}
}

// largestComponent finds the largest strongly connected component using Tarjan's algorithm.
func largestComponent(next [][]int) []int {
	index := make([]int, len(next))
	low := make([]int, len(next))
	done := make([]bool, len(next))
	var stack, largest []int
	count := 0

	var visit func(int)
	visit = func(node int) {
		count++
		index[node], low[node] = count, count
		start := len(stack)
		stack = append(stack, node)

		for _, neighbour := range next[node] {
			if index[neighbour] == 0 {
				visit(neighbour)
				low[node] = min(low[node], low[neighbour])
			} else if !done[neighbour] {
				low[node] = min(low[node], index[neighbour])
			}
		}

		if low[node] != index[node] {
			return
		}
		component := stack[start:]
		for _, member := range component {
			done[member] = true
		}
		if len(component) > len(largest) {
			largest = slices.Clone(component)
		}
		stack = stack[:start]
	}

	for node := range next {
		if index[node] == 0 {
			visit(node)
		}
	}
	slices.Sort(largest)
	return largest
}
