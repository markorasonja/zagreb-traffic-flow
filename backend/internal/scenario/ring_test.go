package scenario

import (
	"cmp"
	"reflect"
	"slices"
	"testing"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/simulation"
)

func newRing(t *testing.T, vehicleCount int, seed uint64) *simulation.Simulation {
	t.Helper()
	sim, err := Ring(vehicleCount, seed)
	if err != nil {
		t.Fatal(err)
	}
	return sim
}

func run(sim *simulation.Simulation, seconds int) {
	for range seconds * 10 {
		sim.Step()
	}
}

func minSpeed(sim *simulation.Simulation) float64 {
	return slices.MinFunc(sim.Vehicles(), func(a, b simulation.Vehicle) int {
		return cmp.Compare(a.Speed, b.Speed)
	}).Speed
}

func TestSameSeedGivesSameResult(t *testing.T) {
	a, b, other := newRing(t, 24, 1), newRing(t, 24, 1), newRing(t, 24, 2)
	for _, sim := range []*simulation.Simulation{a, b, other} {
		run(sim, 500)
		sim.Brake(1)
		run(sim, 500)
	}
	if !reflect.DeepEqual(a.Vehicles(), b.Vehicles()) {
		t.Error("same seed gave different results")
	}
	if reflect.DeepEqual(a.Vehicles(), other.Vehicles()) {
		t.Error("different seeds gave the same result")
	}
}

func TestDenseTrafficHasNoCollisions(t *testing.T) {
	for seed := range uint64(10) {
		sim := newRing(t, 50, seed)
		length := sim.Roads()[0].Length()
		for step := range 5000 {
			if step%500 == 0 {
				sim.Brake(1)
			}
			sim.Step()
			vehicles := sim.Vehicles()
			total := 0.0
			for i, v := range vehicles {
				leader := vehicles[(i+1)%len(vehicles)]
				distance := leader.Position - v.Position
				if distance < 0 {
					distance += length
				}
				total += distance
				if distance <= leader.Length {
					t.Fatalf("seed %d, step %d: vehicle %d hit vehicle %d", seed, step, v.ID, leader.ID)
				}
			}
			if total > length+1e-6 {
				t.Fatalf("seed %d, step %d: vehicles changed order", seed, step)
			}
		}
	}
}

func TestBrakingCausesLastingJamOnlyInDenseTraffic(t *testing.T) {
	tests := []struct {
		vehicles int
		wantJam  bool
	}{
		{vehicles: 16, wantJam: false},
		{vehicles: 24, wantJam: true},
	}
	for _, tt := range tests {
		sim := newRing(t, tt.vehicles, 1)
		run(sim, 300)
		if speed := minSpeed(sim); speed < 8 {
			t.Fatalf("%d vehicles: min speed before braking = %v, want free flow", tt.vehicles, speed)
		}
		sim.Brake(1)
		run(sim, 600)
		if jam := minSpeed(sim) < 1; jam != tt.wantJam {
			t.Errorf("%d vehicles: jam = %v, want %v", tt.vehicles, jam, tt.wantJam)
		}
	}
}

func TestRingRejectsInvalidVehicleCount(t *testing.T) {
	for _, count := range []int{-1, 0, 1000} {
		if _, err := Ring(count, 1); err == nil {
			t.Errorf("%d vehicles: expected an error", count)
		}
	}
}
