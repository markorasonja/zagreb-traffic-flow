package simulation

import (
	"math"
	"reflect"
	"testing"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/network"
)

// A one-way square 1-2-3-4 with a two-way side road 1-5 that ends at node 5.
func testNetwork() []network.Road {
	road := func(id string, from, to network.NodeID, a, b network.Point) network.Road {
		return network.Road{ID: id, From: from, To: to, Points: []network.Point{a, b}, SpeedLimit: testSpeedLimit}
	}
	p1, p2 := network.Point{}, network.Point{X: 50}
	p3, p4 := network.Point{X: 50, Y: 50}, network.Point{Y: 50}
	p5 := network.Point{X: -50}
	return []network.Road{
		road("12", 1, 2, p1, p2),
		road("23", 2, 3, p2, p3),
		road("34", 3, 4, p3, p4),
		road("41", 4, 1, p4, p1),
		road("15", 1, 5, p1, p5),
		road("51", 5, 1, p5, p1),
	}
}

func vehicleOn(road string, id int, position, speed float64) Vehicle {
	v := testVehicle(id, position, speed)
	v.RoadID = road
	return v
}

func TestVehicleOnlyTakesConnectedRoads(t *testing.T) {
	roads := make(map[string]network.Road)
	for _, r := range testNetwork() {
		roads[r.ID] = r
	}
	s, err := New(testNetwork(), []Vehicle{vehicleOn("12", 1, 0, 0)}, Demand{}, 1)
	if err != nil {
		t.Fatal(err)
	}

	visited := make(map[string]bool)
	previous := s.Vehicles()[0]
	for range 5000 {
		s.Step()
		v := s.Vehicles()[0]
		visited[v.RoadID] = true
		if v.RoadID != previous.RoadID && roads[previous.RoadID].To != roads[v.RoadID].From {
			t.Fatalf("vehicle jumped from road %s to %s", previous.RoadID, v.RoadID)
		}
		if previous.RoadID == "51" && v.RoadID == "15" {
			t.Fatal("vehicle turned back although it could continue")
		}
		if v.Position < 0 || v.Position >= roads[v.RoadID].Length() {
			t.Fatalf("position %v is outside road %s", v.Position, v.RoadID)
		}
		previous = v
	}
	if len(visited) != len(roads) {
		t.Errorf("visited %d roads, want all %d", len(visited), len(roads))
	}
}

func TestVehicleBrakesForVehicleOnNextRoad(t *testing.T) {
	s, err := New(testNetwork(), []Vehicle{
		vehicleOn("12", 1, 45, 10),
		vehicleOn("23", 2, 10, 0),
	}, Demand{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	leader, gap, found := s.leader(&s.vehicles[0], 1)
	if !found || leader != 1 || math.Abs(gap-10.5) > 1e-9 {
		t.Fatalf("leader = %d, gap = %v, found = %v, want vehicle 2 at 10.5 m", leader, gap, found)
	}
	s.Step()
	if speed := s.Vehicles()[0].Speed; speed >= 10 {
		t.Errorf("speed = %v, want braking", speed)
	}
}

func TestVehicleAdaptsToSpeedLimit(t *testing.T) {
	road := testRoad()
	road.SpeedLimit = 5
	s, err := New([]network.Road{road}, []Vehicle{testVehicle(1, 0, 14)}, Demand{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	for range 300 {
		before := s.Vehicles()[0].Speed
		s.Step()
		if drop := before - s.Vehicles()[0].Speed; drop > testDriver.ComfortDeceleration*TimeStep+1e-9 {
			t.Fatalf("speed dropped by %v in one step", drop)
		}
	}
	if speed := s.Vehicles()[0].Speed; math.Abs(speed-5) > 0.1 {
		t.Errorf("speed = %v, want about 5", speed)
	}
}

func TestResetRepeatsTurns(t *testing.T) {
	s, err := New(testNetwork(), []Vehicle{vehicleOn("12", 1, 0, 0), vehicleOn("34", 2, 0, 0)}, Demand{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	run := func() []Vehicle {
		for range 3000 {
			s.Step()
		}
		return s.Vehicles()
	}
	first := run()
	s.Reset()
	if second := run(); !reflect.DeepEqual(first, second) {
		t.Errorf("results differ after reset:\n%v\n%v", first, second)
	}
}
