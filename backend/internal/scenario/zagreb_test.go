package scenario

import (
	"reflect"
	"testing"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/simulation"
)

func newZagreb(t *testing.T, vehicleCount int, seed uint64) *simulation.Simulation {
	t.Helper()
	sim, err := Zagreb(vehicleCount, seed)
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
	sim := newZagreb(t, 100, 1)
	run(sim, 300)
	total := 0.0
	vehicles := sim.Vehicles()
	for _, v := range vehicles {
		total += v.Speed
	}
	if average := total / float64(len(vehicles)) * 3.6; average < 25 {
		t.Errorf("average speed = %.1f km/h, want free flow", average)
	}
}

func TestZagrebIsReproducible(t *testing.T) {
	a, b, other := newZagreb(t, 200, 1), newZagreb(t, 200, 1), newZagreb(t, 200, 2)
	for _, sim := range []*simulation.Simulation{a, b, other} {
		run(sim, 600)
	}
	if !reflect.DeepEqual(a.Vehicles(), b.Vehicles()) {
		t.Error("same seed gave different results")
	}
	if reflect.DeepEqual(a.Vehicles(), other.Vehicles()) {
		t.Error("different seeds gave the same result")
	}
}

func TestZagrebRejectsInvalidVehicleCount(t *testing.T) {
	for _, count := range []int{-1, 100000} {
		if _, err := Zagreb(count, 1); err == nil {
			t.Errorf("%d vehicles: expected an error", count)
		}
	}
}
