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

func TestTurnsAvoidTurningBack(t *testing.T) {
	turns := Turns([]Road{
		{ID: "a", From: 1, To: 2},
		{ID: "a-back", From: 2, To: 1},
		{ID: "b", From: 2, To: 3},
	})
	want := [][]int{{2}, {0}, {}}
	for i := range want {
		if !slices.Equal(turns[i], want[i]) {
			t.Errorf("turns from road %d = %v, want %v", i, turns[i], want[i])
		}
	}
}

func TestLargestConnectedKeepsDeadEnds(t *testing.T) {
	roads := []Road{
		{ID: "loop-a", From: 1, To: 2},
		{ID: "loop-b", From: 2, To: 3},
		{ID: "loop-c", From: 3, To: 1},
		{ID: "side-in", From: 4, To: 1},
		{ID: "side-out", From: 1, To: 4},
		{ID: "other", From: 5, To: 4},
	}
	var got []string
	for _, r := range LargestConnected(roads) {
		got = append(got, r.ID)
	}
	want := []string{"loop-a", "loop-b", "loop-c", "side-in", "side-out"}
	if !slices.Equal(got, want) {
		t.Errorf("roads = %v, want %v", got, want)
	}
}
