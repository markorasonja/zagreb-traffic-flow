package simulation

import (
	"math"
	"testing"
)

func TestMetrics(t *testing.T) {
	s := newCrossroads(t, crossroads())
	if m := s.Metrics(); m != (Metrics{}) {
		t.Errorf("metrics without vehicles = %+v", m)
	}
	s.addTrip(1, 50, 10, "Ei", "Wo")
	s.addTrip(2, 50, 0, "Ni", "So")
	if m := s.Metrics(); m.AverageSpeed != 5 || m.Stopped != 1 {
		t.Errorf("average speed = %v with %d stopped, want 5 with 1", m.AverageSpeed, m.Stopped)
	}
}

func TestTripDelay(t *testing.T) {
	s := newCrossroads(t, crossroads())
	s.addTrip(1, 60, 14, "Ei", "Wo")
	v := &s.vehicles[0]
	v.freeTime = s.freeTime(v)
	// 140 m on the first road and 150 m on the second at 14 m/s.
	if want := 290.0 / 14; math.Abs(v.freeTime-want) > 1e-9 {
		t.Fatalf("free time = %v, want %v", v.freeTime, want)
	}
	v.created = -30
	for s.Arrived() == 0 && s.Time() < 60 {
		s.Step()
	}
	m := s.Metrics()
	if m.RecentTrips != 1 || m.AverageDelay < 30 || m.AverageDelay > 35 {
		t.Errorf("delay = %v for %d trips, want slightly over 30 for 1", m.AverageDelay, m.RecentTrips)
	}
	for range int(delayWindow/TimeStep) + 2 {
		s.Step()
	}
	if m := s.Metrics(); m.RecentTrips != 0 {
		t.Error("old trip is still counted")
	}
}

func TestSamples(t *testing.T) {
	v := testVehicle(1, 10, 0)
	v.RoadID = "Ei"
	s, err := New(crossroads(), []Vehicle{v}, Demand{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	for range 5 * sampleSteps / 2 {
		s.Step()
	}
	samples := s.Samples()
	if len(samples) != 2 || samples[1].Time != 20 || samples[1].Vehicles != 1 {
		t.Errorf("samples = %+v, want two", samples)
	}
	for range (maxSamples + 5) * sampleSteps {
		s.updateMetrics()
		s.tick++
	}
	if got := len(s.Samples()); got != maxSamples {
		t.Errorf("%d samples are kept, want %d", got, maxSamples)
	}
	if samples[0].Time != 10 {
		t.Error("returned samples have changed")
	}
	s.Reset()
	if len(s.Samples()) != 0 {
		t.Error("samples remain after a reset")
	}
}
