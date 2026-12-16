package simulation

import (
	"math/rand/v2"
	"testing"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/network"
)

func testDemand(vehiclesPerHour float64) Demand {
	return Demand{
		VehiclesPerHour: vehiclesPerHour,
		VehicleLength:   4.5,
		NewDriver:       func(*rand.Rand) Driver { return testDriver },
	}
}

func TestDemandCreatesAndCompletesTrips(t *testing.T) {
	s, err := New(testNetwork(), nil, testDemand(360), 1)
	if err != nil {
		t.Fatal(err)
	}
	for range 10 * 3600 {
		s.Step()
	}
	created := s.generator.nextID - 1
	if created < 300 || created > 420 {
		t.Errorf("created %d trips in one hour, want about 360", created)
	}
	if total := s.Arrived() + len(s.Vehicles()) + s.Waiting(); total != created {
		t.Errorf("arrived, driving and waiting vehicles add up to %d, want %d", total, created)
	}
	if s.Arrived() < created*9/10 {
		t.Errorf("only %d of %d trips were completed", s.Arrived(), created)
	}
}

func TestVehicleLeavesAtDestination(t *testing.T) {
	s, err := New(testNetwork(), nil, Demand{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	v := vehicleState{Vehicle: vehicleOn("12", 1, 0, 0), road: 0, route: []int{1}, trip: true, end: 25}
	if !s.enter(v) {
		t.Fatal("vehicle could not enter an empty road")
	}
	last := v.Vehicle
	for range 1000 {
		s.Step()
		if len(s.Vehicles()) == 0 {
			break
		}
		last = s.Vehicles()[0]
	}
	if s.Arrived() != 1 || last.RoadID != "23" || last.Position < 20 || last.Position > 25 {
		t.Errorf("arrived = %d, last seen at %v on road %s", s.Arrived(), last.Position, last.RoadID)
	}
}

func TestVehicleWaitsForRoomToEnter(t *testing.T) {
	tests := map[string]struct {
		other    Vehicle
		canEnter bool
	}{
		"far behind":            {vehicleOn("23", 2, 1, 0), true},
		"just ahead":            {vehicleOn("23", 2, 30, 0), false},
		"fast vehicle behind":   {vehicleOn("23", 2, 10, 14), false},
		"fast on previous road": {vehicleOn("12", 2, 45, 14), false},
		"stopped on previous":   {vehicleOn("12", 2, 45, 0), true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s, err := New(testNetwork(), []Vehicle{tt.other}, Demand{}, 1)
			if err != nil {
				t.Fatal(err)
			}
			v := vehicleState{Vehicle: vehicleOn("23", 1, 25, 0), road: 1, route: []int{2}, trip: true, end: 25}
			if got := s.enter(v); got != tt.canEnter {
				t.Errorf("entered = %v, want %v", got, tt.canEnter)
			}
		})
	}
}

func TestNewRejectsInvalidDemand(t *testing.T) {
	incomplete := testDemand(100)
	incomplete.NewDriver = nil
	tests := map[string]struct {
		roads    []network.Road
		vehicles []Vehicle
		demand   Demand
	}{
		"negative rate":    {roads: testNetwork(), demand: testDemand(-1)},
		"missing drivers":  {roads: testNetwork(), demand: incomplete},
		"single road":      {roads: []network.Road{testRoad()}, demand: testDemand(100)},
		"initial vehicles": {roads: testNetwork(), vehicles: []Vehicle{vehicleOn("12", 1, 0, 0)}, demand: testDemand(100)},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := New(tt.roads, tt.vehicles, tt.demand, 1); err == nil {
				t.Error("expected an error")
			}
		})
	}
}
