package simulation

import (
	"math"
	"reflect"
	"testing"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/network"
)

const (
	testRoadLength = 1000
	testSpeedLimit = 14
)

var testDriver = Driver{
	SpeedFactor:         1,
	TimeGap:             1,
	MinGap:              2,
	MaxAcceleration:     1,
	ComfortDeceleration: 2,
}

func testRoad() network.Road {
	return network.Road{ID: "r1", Points: []network.Point{{}, {X: testRoadLength / 2}, {}}, SpeedLimit: testSpeedLimit}
}

func testVehicle(id int, position, speed float64) Vehicle {
	return Vehicle{ID: id, RoadID: "r1", Position: position, Speed: speed, Length: 4.5, Driver: testDriver}
}

func newTestSimulation(t *testing.T, vehicles ...Vehicle) *Simulation {
	t.Helper()
	s, err := New([]network.Road{testRoad()}, vehicles, Demand{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFreeVehicleReachesDesiredSpeed(t *testing.T) {
	s := newTestSimulation(t, testVehicle(1, 0, 0))
	for range 1000 {
		s.Step()
		if speed := s.Vehicles()[0].Speed; speed > testSpeedLimit {
			t.Fatalf("speed %v exceeds desired speed", speed)
		}
	}
	if speed := s.Vehicles()[0].Speed; speed < 0.99*testSpeedLimit {
		t.Errorf("speed = %v, want about %v", speed, testSpeedLimit)
	}
	if math.Abs(s.Time()-100) > 1e-9 {
		t.Errorf("time = %v, want 100", s.Time())
	}
}

func TestVehicleStopsBehindStoppedVehicle(t *testing.T) {
	stopped := testVehicle(2, 300, 0)
	s := newTestSimulation(t, testVehicle(1, 0, 14), stopped)
	for range 1000 {
		s.vehicles[1].brakeStepsLeft = brakeSteps
		s.Step()
	}
	v := s.Vehicles()[0]
	gap := stopped.Position - stopped.Length - v.Position
	if v.Speed > 0.05 || gap < 1.5 || gap > 3 {
		t.Errorf("speed = %v, gap = %v, want a stop about %v m behind", v.Speed, gap, testDriver.MinGap)
	}
}

func TestVehicleFollowsAcrossRoadEnd(t *testing.T) {
	s := newTestSimulation(t, testVehicle(1, 990, 14), testVehicle(2, 10, 0))
	s.Step()
	if speed := s.Vehicles()[0].Speed; speed >= 14 {
		t.Errorf("speed = %v, want braking", speed)
	}
}

func TestInputOrderDoesNotAffectResult(t *testing.T) {
	a, b, c := testVehicle(1, 0, 10), testVehicle(2, 30, 5), testVehicle(3, 60, 8)
	first := newTestSimulation(t, a, b, c)
	second := newTestSimulation(t, c, a, b)
	for range 500 {
		first.Step()
		second.Step()
	}
	x, y := first.Vehicles(), second.Vehicles()
	if !reflect.DeepEqual(x, []Vehicle{y[1], y[2], y[0]}) {
		t.Errorf("results differ:\n%v\n%v", x, y)
	}
}

func TestResetRestoresInitialState(t *testing.T) {
	s := newTestSimulation(t, testVehicle(1, 0, 0), testVehicle(2, 50, 0))
	want := s.Vehicles()
	s.Brake()
	for range 10 {
		s.Step()
	}
	s.Reset()
	if got := s.Vehicles(); s.Time() != 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("time = %v, vehicles = %v, want %v", s.Time(), got, want)
	}
}

func TestNewRejectsInvalidInput(t *testing.T) {
	road, vehicle := testRoad(), testVehicle(1, 0, 0)
	openRoad := testRoad()
	openRoad.To = 1
	noLimit := testRoad()
	noLimit.SpeedLimit = 0
	unknownRoad, noDriver := vehicle, vehicle
	unknownRoad.RoadID = "r2"
	noDriver.Driver = Driver{}

	tests := map[string]struct {
		roads    []network.Road
		vehicles []Vehicle
	}{
		"duplicate road":       {roads: []network.Road{road, road}},
		"road without length":  {roads: []network.Road{{ID: "r1"}}},
		"dead end":             {roads: []network.Road{openRoad}},
		"no speed limit":       {roads: []network.Road{noLimit}},
		"unknown road":         {roads: []network.Road{road}, vehicles: []Vehicle{unknownRoad}},
		"missing driver":       {roads: []network.Road{road}, vehicles: []Vehicle{noDriver}},
		"position off road":    {roads: []network.Road{road}, vehicles: []Vehicle{testVehicle(1, testRoadLength, 0)}},
		"duplicate vehicle":    {roads: []network.Road{road}, vehicles: []Vehicle{vehicle, testVehicle(1, 50, 0)}},
		"overlapping vehicles": {roads: []network.Road{road}, vehicles: []Vehicle{vehicle, testVehicle(2, 3, 0)}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := New(tt.roads, tt.vehicles, Demand{}, 1); err == nil {
				t.Error("expected an error")
			}
		})
	}
}
