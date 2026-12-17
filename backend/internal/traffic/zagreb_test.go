package traffic

import (
	"reflect"
	"testing"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

func zagreb(t *testing.T, minutes int) (*city.City, *Engine) {
	t.Helper()
	c, err := city.Zagreb()
	if err != nil {
		t.Fatal(err)
	}
	e := New(c, c.Times, DefaultSettings(), 7*3600, 1)
	advance(e, minutes)
	return c, e
}

// skipShort leaves out tests that take minutes with the race detector.
func skipShort(t *testing.T) {
	if testing.Short() {
		t.Skip("simulates the whole city")
	}
}

func advance(e *Engine, minutes int) {
	for range int(float64(minutes) * 60 / TimeStep) {
		e.Step()
	}
}

func TestSameResultWithAnyNumberOfWorkers(t *testing.T) {
	minutes := 5
	if testing.Short() {
		minutes = 1
	}
	_, e := zagreb(t, minutes)
	one, many := e.Clone(), e.Clone()
	one.SetWorkers(1)
	many.SetWorkers(8)
	advance(one, minutes)
	advance(many, minutes)
	if a, b := one.Totals(), many.Totals(); !reflect.DeepEqual(a, b) {
		t.Errorf("one worker gives %+v, eight give %+v", a, b)
	}
}

func TestVehiclesKeepApart(t *testing.T) {
	skipShort(t)
	_, e := zagreb(t, 8)
	if e.onRoad() < 1000 {
		t.Fatalf("only %d vehicles", e.onRoad())
	}
	for i := range e.vehicles {
		v := &e.vehicles[i]
		if !v.alive || v.ahead == none {
			continue
		}
		if gap := e.vehicles[v.ahead].position - e.vehicles[v.ahead].length - v.position; gap < -0.5 {
			t.Errorf("vehicle %d is %.1f m inside the next one", v.id, -gap)
		}
	}
}

func TestClosedBridgeIsNotCrossed(t *testing.T) {
	skipShort(t)
	c, e := zagreb(t, 8)
	const bridge = 2
	if e.Totals().Bridges[bridge] == 0 {
		t.Fatal("no vehicle crossed the open bridge")
	}
	e.Close(c.Bridges[bridge].Edges, true)
	// Vehicles that are already on the bridge may leave it.
	advance(e, 2)
	before := e.Totals().Bridges[bridge]
	advance(e, 5)
	if after := e.Totals().Bridges[bridge]; after != before {
		t.Errorf("%d vehicles crossed the closed bridge", after-before)
	}
	e.Apply(e.PlanClosures(nil)())
	advance(e, 5)
	if e.Totals().Bridges[bridge] == before {
		t.Error("no vehicle crossed the bridge after it was opened")
	}
}

func TestSettingsStayInRange(t *testing.T) {
	s := Settings{Demand: 99, Pedestrians: -1, Cycle: 1, Weather: "storm"}.Limited()
	if s.Demand != 2 || s.Pedestrians != 0 || s.Cycle != 40 || s.Weather != Dry {
		t.Errorf("unexpected settings %+v", s)
	}
}
