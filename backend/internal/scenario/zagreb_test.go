package scenario

import (
	"reflect"
	"testing"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/simulation"
)

func newZagreb(t *testing.T, vehiclesPerHour float64, seed uint64) *simulation.Simulation {
	t.Helper()
	sim, err := Zagreb(vehiclesPerHour, seed)
	if err != nil {
		t.Fatal(err)
	}
	return sim
}

func TestZagrebLoads(t *testing.T) {
	roads := newZagreb(t, 0, 1).Roads()
	total := 0.0
	for _, r := range roads {
		total += r.Length()
	}
	if len(roads) < 250 || total < 18000 {
		t.Errorf("network is too small: %d roads, %.0f m", len(roads), total)
	}
}

func TestZagrebTrafficFlows(t *testing.T) {
	sim := newZagreb(t, 1500, 1)
	run(sim, 1800)
	total := 0.0
	vehicles := sim.Vehicles()
	for _, v := range vehicles {
		total += v.Speed
	}
	if average := total / float64(len(vehicles)) * 3.6; average < 15 {
		t.Errorf("average speed = %.1f km/h, want moving traffic", average)
	}
	if sim.Arrived() < 550 {
		t.Errorf("only %d trips were completed", sim.Arrived())
	}
}

func TestZagrebIsReproducible(t *testing.T) {
	a, b, other := newZagreb(t, 3000, 1), newZagreb(t, 3000, 1), newZagreb(t, 3000, 2)
	for _, sim := range []*simulation.Simulation{a, b, other} {
		run(sim, 600)
	}
	if !reflect.DeepEqual(a.Vehicles(), b.Vehicles()) || a.Arrived() != b.Arrived() {
		t.Error("same seed gave different results")
	}
	if reflect.DeepEqual(a.Vehicles(), other.Vehicles()) {
		t.Error("different seeds gave the same result")
	}

	want := a.Vehicles()
	a.Reset()
	run(a, 600)
	if !reflect.DeepEqual(a.Vehicles(), want) {
		t.Error("reset gave a different result")
	}
}

func TestZagrebRejectsNegativeDemand(t *testing.T) {
	if _, err := Zagreb(-1, 1); err == nil {
		t.Error("expected an error")
	}
}
