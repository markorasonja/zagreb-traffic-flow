package scenario

import "testing"

func TestZagrebLoads(t *testing.T) {
	sim, err := Zagreb()
	if err != nil {
		t.Fatal(err)
	}
	roads := sim.Roads()
	total := 0.0
	for _, r := range roads {
		total += r.Length()
	}
	t.Logf("%d roads, %.1f km", len(roads), total/1000)
	if len(roads) < 250 || total < 18000 {
		t.Errorf("network is too small: %d roads, %.0f m", len(roads), total)
	}
}
