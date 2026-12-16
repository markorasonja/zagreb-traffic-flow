package osm

import (
	"math"
	"strings"
	"testing"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/network"
)

// A two-way street 1-2-3 is crossed at node 2 by a one-way loop 2-4-5-2.
// Node 6 is only reachable through a private road.
const testData = `{"elements": [
	{"type": "way", "id": 100, "nodes": [1, 2, 3], "tags": {"highway": "residential", "maxspeed": "30"}},
	{"type": "way", "id": 200, "nodes": [2, 4, 5, 2], "tags": {"highway": "secondary", "oneway": "yes"}},
	{"type": "way", "id": 300, "nodes": [3, 6], "tags": {"highway": "residential", "access": "private"}},
	{"type": "way", "id": 400, "nodes": [3, 6], "tags": {"highway": "footway"}},
	{"type": "node", "id": 1, "lat": 45.80, "lon": 15.97},
	{"type": "node", "id": 2, "lat": 45.80, "lon": 15.98},
	{"type": "node", "id": 3, "lat": 45.80, "lon": 15.99},
	{"type": "node", "id": 4, "lat": 45.81, "lon": 15.98},
	{"type": "node", "id": 5, "lat": 45.81, "lon": 15.99},
	{"type": "node", "id": 6, "lat": 45.80, "lon": 16.00}
]}`

func TestRead(t *testing.T) {
	roads, err := Read(strings.NewReader(testData))
	if err != nil {
		t.Fatal(err)
	}

	byID := make(map[string]network.Road)
	for _, r := range roads {
		byID[r.ID] = r
	}
	want := map[string][2]network.NodeID{
		"100-0":  {1, 2},
		"100-0r": {2, 1},
		"100-1":  {2, 3},
		"100-1r": {3, 2},
		"200-0":  {2, 2},
	}
	if len(byID) != len(want) {
		t.Errorf("got %d roads, want %d: %v", len(byID), len(want), byID)
	}
	for id, nodes := range want {
		if r := byID[id]; r.From != nodes[0] || r.To != nodes[1] {
			t.Errorf("road %s connects %d-%d, want %v", id, r.From, r.To, nodes)
		}
	}

	if got := len(byID["200-0"].Points); got != 4 {
		t.Errorf("loop has %d points, want 4", got)
	}
	if got := byID["100-0"].Length(); math.Abs(got-775) > 2 {
		t.Errorf("length = %v, want about 775 m", got)
	}
	if got := byID["100-0"].SpeedLimit * 3.6; math.Abs(got-30) > 1e-9 {
		t.Errorf("speed limit = %v, want 30 km/h", got)
	}
	if got := byID["200-0"].SpeedLimit * 3.6; math.Abs(got-50) > 1e-9 {
		t.Errorf("default speed limit = %v, want 50 km/h", got)
	}
}

func TestReadRejectsInvalidData(t *testing.T) {
	tests := map[string]string{
		"invalid JSON": `{`,
		"no roads":     `{"elements": []}`,
		"missing node": `{"elements": [{"type": "way", "id": 1, "nodes": [1, 2], "tags": {"highway": "primary"}}]}`,
	}
	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Read(strings.NewReader(data)); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestDirections(t *testing.T) {
	tests := []struct {
		tags              map[string]string
		forward, backward bool
	}{
		{map[string]string{}, true, true},
		{map[string]string{"oneway": "yes"}, true, false},
		{map[string]string{"oneway": "-1"}, false, true},
		{map[string]string{"junction": "roundabout"}, true, false},
		{map[string]string{"highway": "motorway", "oneway": "no"}, true, true},
	}
	for _, tt := range tests {
		forward, backward := directions(tt.tags)
		if forward != tt.forward || backward != tt.backward {
			t.Errorf("%v: directions = %v, %v", tt.tags, forward, backward)
		}
	}
}

func TestPriority(t *testing.T) {
	nodes := map[int64]element{
		2: {Tags: map[string]string{"highway": "give_way", "direction": "forward"}},
		4: {Tags: map[string]string{"highway": "stop"}},
	}
	points := map[int64]network.Point{1: {X: 0}, 2: {X: 10}, 3: {X: 20}, 4: {X: 100}, 5: {X: 200}}
	tertiary := map[string]string{"highway": "tertiary"}

	tests := map[string]struct {
		tags      map[string]string
		ids       []int64
		direction string
		want      int
	}{
		"sign near end":      {tertiary, []int64{1, 2, 3}, "forward", priorityYield},
		"opposite direction": {tertiary, []int64{3, 2, 1}, "backward", priorityTertiary},
		"sign far from end":  {tertiary, []int64{3, 4, 5}, "forward", priorityTertiary},
		"roundabout":         {map[string]string{"highway": "tertiary", "junction": "roundabout"}, []int64{1, 3}, "forward", priorityRoundabout},
		"residential":        {map[string]string{"highway": "residential"}, []int64{1, 3}, "forward", priorityMinor},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := priority(tt.tags, tt.ids, nodes, points, tt.direction); got != tt.want {
				t.Errorf("priority = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestSignal(t *testing.T) {
	points := map[int64]network.Point{1: {X: 0}, 2: {X: 50}, 3: {X: 80}, 4: {X: 100}}
	tests := map[string]struct {
		node int64
		tags map[string]string
		want bool
	}{
		"matching direction": {3, map[string]string{"highway": "traffic_signals", "traffic_signals:direction": "forward"}, true},
		"opposite direction": {3, map[string]string{"highway": "traffic_signals", "traffic_signals:direction": "backward"}, false},
		"at the end":         {4, map[string]string{"highway": "traffic_signals"}, true},
		"far from the end":   {2, map[string]string{"highway": "traffic_signals"}, false},
		"at the start":       {1, map[string]string{"highway": "traffic_signals"}, false},
		"flashing":           {3, map[string]string{"highway": "traffic_signals", "traffic_signals": "blink_mode"}, false},
		"no signal":          {3, map[string]string{"highway": "crossing"}, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			nodes := map[int64]element{tt.node: {Tags: tt.tags}}
			if got := signal([]int64{1, 2, 3, 4}, nodes, points, "forward"); got != tt.want {
				t.Errorf("signal = %v, want %v", got, tt.want)
			}
		})
	}
}
