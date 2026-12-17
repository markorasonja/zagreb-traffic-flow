// Package experiment tests which bridge the city can least do without.
//
// Many assumptions of the simulation are uncertain. Every variant therefore draws
// them at random, runs the same traffic with and without each bridge, and compares the results.
package experiment

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/traffic"
)

const (
	warmUp = 75 * 60
	// Bridges are closed for this long.
	duration = 60 * 60
)

//go:embed results.json
var saved []byte

// Results hold all variants of an experiment.
type Results struct {
	Minutes int `json:"minutes"`
	// Noise is the usual difference between two runs with the same assumptions and all bridges open.
	Noise    float64   `json:"noise"`
	Bridges  []Bridge  `json:"bridges"`
	Variants []Variant `json:"variants"`
}

// Bridge summarises the effect of closing one bridge in all variants.
type Bridge struct {
	Name string `json:"name"`
	// Values are additional vehicle hours. Low and High hold 80 % of the variants.
	Median float64 `json:"median"`
	Low    float64 `json:"low"`
	High   float64 `json:"high"`
	// Worst is the share of variants in which this bridge matters most.
	Worst float64 `json:"worst"`
	// Vehicles is the mean number of crossings an hour when the bridge is open.
	Vehicles float64 `json:"vehicles"`
}

// Variant is one set of assumptions.
type Variant struct {
	Settings traffic.Settings `json:"settings"`
	Hour     float64          `json:"hour"`
	Seed     uint64           `json:"seed"`
	// Base is the time all vehicles spend with every bridge open, in hours.
	Base float64 `json:"base"`
	// Extra holds additional vehicle hours without every bridge.
	Extra    []float64 `json:"extra"`
	Vehicles []float64 `json:"vehicles"`
	// Control is the difference made by a change that does not matter.
	Control float64 `json:"control"`
}

// Saved returns the results of the last published experiment, or nil.
func Saved() (*Results, error) {
	var r *Results
	err := json.Unmarshal(saved, &r)
	return r, err
}

// Assumptions draws the settings of a variant.
func Assumptions(seed uint64) Variant {
	r := rand.New(rand.NewPCG(seed, 99))
	between := func(low, high float64) float64 { return math.Round((low+r.Float64()*(high-low))*100) / 100 }
	s := traffic.DefaultSettings()
	s.Demand = between(0.75, 1.05)
	s.Pedestrians = between(0.5, 2)
	s.Incidents = between(0.5, 2)
	s.Cycle = math.Round(between(60, 120))
	s.Informed = between(0.1, 0.9)
	s.Caution = between(0.9, 1.15)
	switch p := r.Float64(); {
	case p < 0.25:
		s.Weather = traffic.Rain
	case p < 0.32:
		s.Weather = traffic.Fog
	}
	hours := []float64{7, 7.5, 12, 15.5, 16}
	return Variant{Settings: s, Hour: hours[r.IntN(len(hours))], Seed: seed}
}

// Run simulates a number of variants and calls report after each.
func Run(c *city.City, variants int, report func(Variant)) *Results {
	base := traffic.New(c, c.Times, traffic.DefaultSettings(), 0, 1)
	results := &Results{Minutes: duration / 60}
	for seed := range variants {
		v := Assumptions(uint64(seed) + 1)
		base.Restart(v.Settings, v.Hour*3600-warmUp, v.Seed)
		base.SetWorkers(runtime.NumCPU())
		advance(base, warmUp)
		v.compare(c, base)
		results.Variants = append(results.Variants, v)
		results.summarise(c)
		report(v)
	}
	return results
}

func advance(e *traffic.Engine, seconds float64) {
	for range int(seconds / traffic.TimeStep) {
		e.Step()
	}
}

// compare continues the same traffic with all bridges and without each of them.
func (v *Variant) compare(c *city.City, base *traffic.Engine) {
	runs := make([]*traffic.Engine, len(c.Bridges)+2)
	control := len(runs) - 1
	before := base.Totals()
	for i := range runs {
		runs[i] = base.Clone()
		runs[i].SetWorkers(1)
		switch {
		case i == control:
			// A tiny change makes every later event different, as it would be on another day.
			settings := v.Settings
			settings.Informed += 0.001
			runs[i].SetSettings(settings)
		case i > 0:
			runs[i].Close(c.Bridges[i-1].Edges, true)
		}
	}
	var group sync.WaitGroup
	slots := make(chan struct{}, runtime.NumCPU())
	for _, e := range runs {
		group.Add(1)
		go func() {
			defer group.Done()
			slots <- struct{}{}
			advance(e, duration)
			<-slots
		}()
	}
	group.Wait()
	open := runs[0].Totals()
	v.Base = math.Round(cost(open) - cost(before))
	v.Control = math.Round(cost(runs[control].Totals()) - cost(open))
	for i, e := range runs[1:control] {
		v.Extra = append(v.Extra, math.Round(cost(e.Totals())-cost(open)))
		v.Vehicles = append(v.Vehicles, float64(open.Bridges[i]-before.Bridges[i])*3600/duration)
	}
}

// cost is the time spent by all vehicles in hours. Vehicles that gave up count as half an hour each.
func cost(t traffic.Totals) float64 {
	return t.Spent + float64(t.Abandoned)*0.5
}

func (r *Results) summarise(c *city.City) {
	r.Bridges = nil
	worst := make([]int, len(c.Bridges))
	for _, v := range r.Variants {
		worst[slices.Index(v.Extra, slices.Max(v.Extra))]++
	}
	n := len(r.Variants)
	noise := make([]float64, n)
	for i, v := range r.Variants {
		noise[i] = math.Abs(v.Control)
	}
	slices.Sort(noise)
	r.Noise = noise[n/2]
	for i, bridge := range c.Bridges {
		values, vehicles := make([]float64, n), 0.0
		for k, v := range r.Variants {
			values[k] = v.Extra[i]
			vehicles += v.Vehicles[i]
		}
		slices.Sort(values)
		at := func(share float64) float64 { return values[int(math.Round(share*float64(n-1)))] }
		r.Bridges = append(r.Bridges, Bridge{
			Name: bridge.Name, Median: at(0.5), Low: at(0.1), High: at(0.9),
			Worst: float64(worst[i]) / float64(n), Vehicles: math.Round(vehicles / float64(n)),
		})
	}
	slices.SortStableFunc(r.Bridges, func(a, b Bridge) int { return cmp.Compare(b.Median, a.Median) })
}
