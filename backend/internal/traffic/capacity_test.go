package traffic

import (
	"math/rand/v2"
	"testing"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

// straightCity returns a road whose parts have the given numbers of lanes.
func straightCity(speed float32, signal bool, lanes ...uint8) *city.City {
	c := &city.City{Junctions: make([]city.Junction, len(lanes)+1)}
	if signal {
		c.Junctions[1].Signal = true
	}
	for i, n := range lanes {
		x := float32(i) * 510
		first := int32(len(c.Moves))
		if i+1 < len(lanes) {
			c.Moves = append(c.Moves, city.Move{
				From: int32(i), To: int32(i + 1), Length: 10, Speed: speed, Lanes: 1<<n - 1,
				Points: []city.Point{{X: x + 500}, {X: x + 510}},
			})
		}
		c.Edges = append(c.Edges, city.Edge{
			Class: city.Motorway, From: int32(i), To: int32(i + 1), Length: 500, Speed: speed, Lanes: n,
			Offset: -laneWidth * float32(n-1) / 2, Points: []city.Point{{X: x}, {X: x + 500}},
			Bridge: -1, Reverse: -1, FirstMove: first, MoveCount: int32(len(c.Moves)) - first,
		})
	}
	last := int32(len(lanes) - 1)
	c.Zones = []city.Zone{{}}
	c.Destinations = []city.Destination{{Edge: last, Position: 490}}
	return c
}

// exitCity returns a motorway where every third vehicle takes an exit.
func exitCity() *city.City {
	c := straightCity(30, false, 2, 3, 2)
	exit := c.Edges[2]
	exit.Lanes, exit.Offset, exit.Speed, exit.From = 1, 0, 20, 2
	exit.Points = []city.Point{{X: 1020, Y: -6}, {X: 1500, Y: -100}}
	c.Edges = append(c.Edges, exit)
	c.Moves = append(c.Moves, city.Move{
		From: 1, To: 3, Length: 12, Speed: 18, Lanes: 4, Angle: -0.2, Points: []city.Point{{X: 1010}, {X: 1020, Y: -6}},
	})
	c.Edges[1].MoveCount = 2
	c.Moves[1].Lanes = 3
	c.Edges[2].FirstMove, c.Edges[3].FirstMove = 3, 3
	c.Destinations = append(c.Destinations, city.Destination{Edge: 3, Position: 480})
	return c
}

// hourlyFlow returns how many vehicles an hour leave a road that is always full at its start.
func hourlyFlow(c *city.City) float64 {
	settings := DefaultSettings()
	settings.Incidents = 0
	e := New(c, nil, settings, 12*3600, 1)
	r := rand.New(rand.NewPCG(1, 1))
	arrived := 0
	for step := range 7200 {
		if step == 2400 {
			arrived = e.metrics.arrived
		}
		for len(e.waiting) < 8 {
			e.request(r, pickKind(r), 0, 1, int32(r.IntN(3)/2*(len(c.Destinations)-1)), e.Time())
		}
		e.Step()
	}
	return float64(e.metrics.arrived-arrived) * 3600 / (4800 * TimeStep)
}

func TestLaneCapacity(t *testing.T) {
	for _, test := range []struct {
		name      string
		city      *city.City
		low, high float64
	}{
		{"one lane", straightCity(14, false, 1, 1, 1), 1400, 2000},
		{"two lanes", straightCity(14, false, 2, 2, 2), 2800, 4000},
		{"two lanes into one", straightCity(14, false, 2, 1, 1), 1300, 2000},
		{"three lanes into two", straightCity(14, false, 3, 2, 2), 2600, 4000},
		{"motorway, three lanes into two", straightCity(30, false, 3, 2, 2), 2500, 4400},
		{"short third lane", straightCity(30, false, 2, 3, 2), 2500, 4400},
		{"exit", exitCity(), 2500, 4400},
		{"traffic light", straightCity(14, true, 1, 1), 750, 1250},
	} {
		flow := hourlyFlow(test.city)
		t.Logf("%s: %.0f vehicles an hour", test.name, flow)
		if flow < test.low || flow > test.high {
			t.Errorf("%s: flow %.0f is not between %.0f and %.0f", test.name, flow, test.low, test.high)
		}
	}
}
