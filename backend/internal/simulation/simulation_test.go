package simulation

import (
	"math"
	"slices"
	"testing"
)

func newTestSimulation(t *testing.T) *Simulation {
	t.Helper()
	s, err := New(
		[]Road{{ID: "r1", End: Point{X: 60, Y: 80}}},
		[]Vehicle{{ID: 1, RoadID: "r1", Speed: 10}},
	)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func steps(s *Simulation, n int) {
	for range n {
		s.Step()
	}
}

func assertClose(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func TestStepAdvancesTimeAndPosition(t *testing.T) {
	s := newTestSimulation(t)
	steps(s, 25)
	assertClose(t, "time", s.Time(), 2.5)
	assertClose(t, "position", s.Vehicles()[0].Position, 25)
}

func TestVehicleReturnsToRoadStart(t *testing.T) {
	s := newTestSimulation(t)
	steps(s, 105)
	assertClose(t, "position", s.Vehicles()[0].Position, 5)
}

func TestResetRestoresInitialState(t *testing.T) {
	s := newTestSimulation(t)
	want := s.Vehicles()
	steps(s, 10)
	s.Reset()
	assertClose(t, "time", s.Time(), 0)
	if got := s.Vehicles(); !slices.Equal(got, want) {
		t.Errorf("vehicles = %v, want %v", got, want)
	}
}

func TestNewRejectsInvalidInput(t *testing.T) {
	road := Road{ID: "r1", End: Point{X: 100}}
	tests := map[string]struct {
		roads    []Road
		vehicles []Vehicle
	}{
		"duplicate road":   {roads: []Road{road, road}},
		"zero length road": {roads: []Road{{ID: "r1"}}},
		"unknown road":     {roads: []Road{road}, vehicles: []Vehicle{{ID: 1, RoadID: "r2"}}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := New(tt.roads, tt.vehicles); err == nil {
				t.Error("expected an error")
			}
		})
	}
}
