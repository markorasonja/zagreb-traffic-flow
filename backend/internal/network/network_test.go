package network

import (
	"slices"
	"testing"
)

func TestLength(t *testing.T) {
	r := Road{Points: []Point{{}, {X: 3, Y: 4}, {X: 3, Y: 10}}}
	if got := r.Length(); got != 11 {
		t.Errorf("length = %v, want 11", got)
	}
}

func TestLargestConnected(t *testing.T) {
	roads := []Road{
		{ID: "pair-a", From: 10, To: 11},
		{ID: "pair-b", From: 11, To: 10},
		{ID: "entry", From: 10, To: 1},
		{ID: "loop-a", From: 1, To: 2},
		{ID: "loop-b", From: 2, To: 3},
		{ID: "loop-c", From: 3, To: 1},
		{ID: "dead-end", From: 3, To: 4},
	}
	var got []string
	for _, r := range LargestConnected(roads) {
		got = append(got, r.ID)
	}
	if want := []string{"loop-a", "loop-b", "loop-c"}; !slices.Equal(got, want) {
		t.Errorf("roads = %v, want %v", got, want)
	}
}

func TestLargestConnectedWithoutRoads(t *testing.T) {
	if got := LargestConnected(nil); len(got) != 0 {
		t.Errorf("roads = %v, want none", got)
	}
}
