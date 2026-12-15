// Package network describes roads as a directed graph.
// Coordinates and lengths are in metres, speeds in metres per second.
package network

import "math"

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
}

func (r Road) Length() float64 {
	length := 0.0
	for i := 1; i < len(r.Points); i++ {
		a, b := r.Points[i-1], r.Points[i]
		length += math.Hypot(b.X-a.X, b.Y-a.Y)
	}
	return length
}

// LargestConnected returns the roads of the largest part of the network
// in which every node can be reached from every other node.
func LargestConnected(roads []Road) []Road {
	component := components(roads)
	sizes := make(map[int]int)
	for _, c := range component {
		sizes[c]++
	}
	largest := 0
	for c := range len(sizes) {
		if sizes[c] > sizes[largest] {
			largest = c
		}
	}

	var result []Road
	for _, r := range roads {
		if component[r.From] == largest && component[r.To] == largest {
			result = append(result, r)
		}
	}
	return result
}

// components assigns each node to a strongly connected component using Tarjan's algorithm.
func components(roads []Road) map[NodeID]int {
	next := make(map[NodeID][]NodeID)
	for _, r := range roads {
		next[r.From] = append(next[r.From], r.To)
	}

	component := make(map[NodeID]int)
	index := make(map[NodeID]int)
	low := make(map[NodeID]int)
	var stack []NodeID
	count := 0

	var visit func(NodeID)
	visit = func(node NodeID) {
		index[node] = len(index)
		low[node] = index[node]
		stack = append(stack, node)

		for _, neighbour := range next[node] {
			if _, visited := index[neighbour]; !visited {
				visit(neighbour)
				low[node] = min(low[node], low[neighbour])
			} else if _, assigned := component[neighbour]; !assigned {
				low[node] = min(low[node], index[neighbour])
			}
		}

		if low[node] != index[node] {
			return
		}
		for {
			last := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			component[last] = count
			if last == node {
				break
			}
		}
		count++
	}

	for _, r := range roads {
		for _, node := range []NodeID{r.From, r.To} {
			if _, visited := index[node]; !visited {
				visit(node)
			}
		}
	}
	return component
}
