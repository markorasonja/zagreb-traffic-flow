package simulation

import (
	"os"
	"testing"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/network"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/osm"
)

// signalCrossroads has lights on all arms. East and west are green first.
func signalCrossroads(t *testing.T) *Simulation {
	t.Helper()
	roads := crossroads()
	for i := range roads {
		roads[i].Signal = roads[i].To == 0
		if roads[i].ID == "Ei" || roads[i].ID == "Wi" {
			roads[i].Priority = 1
		}
	}
	return newCrossroads(t, roads)
}

// redLightCheck finds vehicles that pass a stop line
// after the light has been red for longer than the clearance time.
type redLightCheck struct {
	redSteps map[int]int
	before   map[int]vehicleState
}

func newRedLightCheck() *redLightCheck {
	return &redLightCheck{redSteps: make(map[int]int), before: make(map[int]vehicleState)}
}

func (c *redLightCheck) step(t *testing.T, s *Simulation) {
	t.Helper()
	const tolerance = 0.5
	clear(c.before)
	for _, v := range s.vehicles {
		c.before[v.ID] = v
	}
	s.Step()
	for i := range s.roads {
		c.redSteps[i]++
		if s.light(i) != Red {
			c.redSteps[i] = 0
		}
	}
	for i := range s.vehicles {
		v := &s.vehicles[i]
		old, exists := c.before[v.ID]
		if !exists {
			continue
		}
		line := s.roads[old.road].stopLine + tolerance
		passed := old.Position < line && (v.road != old.road || v.Position >= line)
		if passed && c.redSteps[old.road] > redSteps {
			t.Fatalf("%.1f s: vehicle %d passed a red light on %s", s.Time(), v.ID, old.RoadID)
		}
	}
}

func TestSignalPhases(t *testing.T) {
	s := signalCrossroads(t)
	east, west := s.roadIndex["Ei"], s.roadIndex["Wi"]
	north, south := s.roadIndex["Ni"], s.roadIndex["Si"]
	seen := make(map[Light]int)
	for range cycleSteps {
		seen[s.light(east)]++
		if s.light(east) != s.light(west) || s.light(north) != s.light(south) {
			t.Fatalf("%.1f s: opposite directions have different lights", s.Time())
		}
		if s.light(east) != Red && s.light(north) != Red {
			t.Fatalf("%.1f s: crossing directions may both enter", s.Time())
		}
		s.Step()
	}
	if seen[Green] != greenSteps || seen[Yellow] != yellowSteps {
		t.Errorf("one cycle has lights %v", seen)
	}
	if s.light(east) != Green {
		t.Error("lights do not repeat after one cycle")
	}
}

func TestNearbyIntersectionsShareSignal(t *testing.T) {
	for distance, want := range map[float64]bool{30: true, 100: false} {
		// A main road crosses two one-way streets.
		point := func(x, y float64) network.Point { return network.Point{X: x, Y: y} }
		roads := []network.Road{
			{ID: "main1", From: 1, To: 2, Points: []network.Point{point(-100, 0), point(0, 0)}, Priority: 1, Signal: true},
			{ID: "main2", From: 2, To: 3, Points: []network.Point{point(0, 0), point(distance, 0)}, Priority: 1, Signal: true},
			{ID: "main3", From: 3, To: 1, Points: []network.Point{point(distance, 0), point(distance+100, 0)}},
			{ID: "up", From: 1, To: 2, Points: []network.Point{point(0, -100), point(0, 0)}, Signal: true},
			{ID: "down", From: 1, To: 3, Points: []network.Point{point(distance, 100), point(distance, 0)}, Priority: 2, Signal: true},
		}
		for i := range roads {
			roads[i].SpeedLimit = 14
		}
		s := newCrossroads(t, roads)
		same := s.light(s.roadIndex["up"]) == s.light(s.roadIndex["down"])
		if same != want {
			t.Errorf("at %v m, side streets share a light = %v, want %v", distance, same, want)
		}
		if distance == 30 && s.light(s.roadIndex["main1"]) != s.light(s.roadIndex["main2"]) {
			t.Error("main road has different lights at nearby intersections")
		}
	}
}

func TestVehicleWaitsForGreen(t *testing.T) {
	s := signalCrossroads(t)
	s.addTrip(1, 100, 10, "Ni", "So")
	check := newRedLightCheck()
	for s.Time() < phaseSteps*TimeStep {
		check.step(t, s)
	}
	if v := s.vehicles[0]; v.RoadID != "Ni" || v.Speed > 0.1 {
		t.Errorf("vehicle is on %s with speed %v, want it to wait", v.RoadID, v.Speed)
	}
	for range greenSteps {
		check.step(t, s)
	}
	if s.Arrived() != 1 {
		t.Error("vehicle did not cross on green")
	}
}

func TestVehicleStopsOnYellowOnlyWhenPossible(t *testing.T) {
	tests := map[string]struct {
		position float64
		want     string
	}{
		"far from the light":   {150, "Ei"},
		"close to the light":   {185, "Wo"},
		"behind the stop line": {197, "Wo"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s := signalCrossroads(t)
			s.addTrip(1, tt.position, 13, "Ei", "Wo")
			s.tick = greenSteps - 2
			for range 80 {
				s.Step()
				s.checkCrossings(t)
			}
			if got := s.vehicles[0].RoadID; got != tt.want {
				t.Errorf("vehicle is on %s, want %s", got, tt.want)
			}
		})
	}
}

func TestLeftTurnYieldsAtSignal(t *testing.T) {
	s := signalCrossroads(t)
	s.roads[s.roadIndex["Ei"]].Priority = 2
	a, b := &vehicleState{Vehicle: Vehicle{ID: 1}}, &vehicleState{Vehicle: Vehicle{ID: 2}}
	if s.goesFirst(a, s.testTurn("Ei", "So"), b, s.testTurn("Wi", "Eo")) {
		t.Error("left turn goes before oncoming traffic")
	}
}

func TestQueueLeavesOnGreen(t *testing.T) {
	s := signalCrossroads(t)
	for i := range 20 {
		s.addTrip(i+1, 194-7*float64(i), 0, "Ei", "Wo")
	}
	for range phaseSteps {
		s.Step()
		s.checkCrossings(t)
	}
	crossed := 20 - len(s.roads[s.roadIndex["Ei"]].vehicles)
	// About one vehicle every two seconds is common for one lane.
	if crossed < 12 || crossed > 18 {
		t.Errorf("%d vehicles crossed during one green light", crossed)
	}
}

func TestZagrebSignals(t *testing.T) {
	file, err := os.Open("../scenario/zagreb.json")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	roads, err := osm.Read(file)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(roads, nil, testDemand(1500), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Signals()) == 0 {
		t.Fatal("no traffic lights")
	}
	check := newRedLightCheck()
	for range 18000 {
		check.step(t, s)
		s.checkCrossings(t)
	}
}
