package experiment

import (
	"testing"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

func TestSummary(t *testing.T) {
	c := &city.City{Bridges: []city.Bridge{{Name: "small"}, {Name: "large"}}}
	r := Results{Variants: []Variant{
		{Extra: []float64{10, 100}, Vehicles: []float64{200, 1000}, Control: 5},
		{Extra: []float64{20, 300}, Vehicles: []float64{200, 2000}, Control: -7},
		{Extra: []float64{90, 80}, Vehicles: []float64{200, 3000}, Control: 1},
	}}
	r.summarise(c)
	if r.Noise != 5 {
		t.Errorf("noise is %v, want 5", r.Noise)
	}
	first := r.Bridges[0]
	if first.Name != "large" || first.Median != 100 || first.Low != 80 || first.High != 300 || first.Vehicles != 2000 {
		t.Errorf("unexpected first bridge %+v", first)
	}
	if first.Worst < 0.66 || first.Worst > 0.67 {
		t.Errorf("large bridge matters most in %v of variants, want 2/3", first.Worst)
	}
}

func TestAssumptionsAreRepeatable(t *testing.T) {
	if a, b := Assumptions(7), Assumptions(7); a.Settings != b.Settings || a.Hour != b.Hour {
		t.Error("the same seed gives different assumptions")
	}
	if Assumptions(7).Settings == Assumptions(8).Settings {
		t.Error("different seeds give the same assumptions")
	}
}
