package traffic

import (
	"math"
	"math/rand/v2"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

// Incidents on a usual dry day. These numbers are assumptions.
const (
	dailyBreakdowns = 120.0
	dailyCrashes    = 35.0
	breakdownTime   = 20 * 60.0
	crashTime       = 35 * 60.0
	// On roads with one lane a vehicle is pushed aside sooner.
	pushAsideTime = 4 * 60.0

	// People need about this time to cross the street.
	walkTime = 7.0
	// Groups of people per hour at an average crossing at the busiest time.
	hourlyWalkers = 40.0
)

// Incident is a breakdown or a crash that blocks a lane.
type Incident struct {
	ID    uint32
	Crash bool
	Edge  int32
	Start float64
	End   float64
	X, Y  float32

	vehicles [2]int32
	ids      [2]uint32
}

func (e *Engine) updateIncidents(now, distance float64) {
	kept := e.incidents[:0]
	for _, i := range e.incidents {
		if now < i.End {
			kept = append(kept, i)
			continue
		}
		for k, v := range i.vehicles {
			if v != none && e.vehicles[v].alive && e.vehicles[v].id == i.ids[k] {
				e.remove(v)
				e.metrics.towed++
			}
		}
	}
	e.incidents = kept

	if distance == 0 {
		return
	}
	r := rand.New(&e.luck)
	perStep := atTime(&hourly, now) / 3600 * TimeStep * e.settings.Incidents * e.settings.Demand
	for range poisson(r, dailyBreakdowns*perStep) {
		e.addIncident(r, false, now)
	}
	for range poisson(r, dailyCrashes*perStep*e.weather.crashes) {
		e.addIncident(r, true, now)
	}
}

// addIncident stops a random vehicle. Busier roads are hit more often.
func (e *Engine) addIncident(r *rand.Rand, crashed bool, now float64) {
	duration := breakdownTime
	if crashed {
		duration = crashTime
	}
	duration *= math.Max(0.3, 1+0.4*r.NormFloat64())
	start := r.IntN(len(e.vehicles))
	for k := range 200 {
		i := int32((start + k*7919) % len(e.vehicles))
		v := &e.vehicles[i]
		if !v.alive || v.trouble != noTrouble || v.position < 5 {
			continue
		}
		if crashed && (v.speed < 4 || v.ahead == none && v.behind == none) {
			continue
		}
		e.stop(i, crashed, duration, now)
		return
	}
}

func (e *Engine) stop(i int32, crashed bool, duration, now float64) {
	v := &e.vehicles[i]
	if e.city.Edges[v.edge].Lanes == 1 {
		duration = math.Min(duration, pushAsideTime*(0.6+duration/crashTime))
	}
	incident := Incident{
		ID: v.id, Crash: crashed, Edge: v.edge, Start: now, End: now + duration,
		vehicles: [2]int32{i, none}, ids: [2]uint32{v.id, 0},
	}
	v.trouble = breakdown
	if crashed {
		v.trouble = crash
		other := v.behind
		if other == none {
			other = v.ahead
		}
		if o := &e.vehicles[other]; o.trouble == noTrouble && o.position > 0 {
			o.trouble = crash
			incident.vehicles[1], incident.ids[1] = other, o.id
		}
		e.metrics.crashes++
	} else {
		e.metrics.breakdowns++
	}
	incident.X, incident.Y = e.place(v)
	e.incidents = append(e.incidents, incident)
}

// AddIncident stops a vehicle on a given edge, if there is one.
func (e *Engine) AddIncident(edge int32, crashed bool) bool {
	first := e.firstLane[edge]
	best := none
	for lane := first; lane < first+int32(e.city.Edges[edge].Lanes); lane++ {
		for i := e.head[lane]; i != none; i = e.vehicles[i].behind {
			if v := &e.vehicles[i]; v.trouble == noTrouble && v.position > 5 && v.position < e.city.Edges[edge].Length-5 {
				if !crashed || v.ahead != none || v.behind != none {
					best = i
				}
			}
		}
	}
	if best == none {
		return false
	}
	duration := breakdownTime
	if crashed {
		duration = crashTime
	}
	e.stop(best, crashed, duration, e.Time())
	return true
}

// Incidents returns current incidents. The result is valid until the next step.
func (e *Engine) Incidents() []Incident { return e.incidents }

// updateCrossings lets people step onto crossings without lights.
func (e *Engine) updateCrossings(now float64) {
	r := rand.New(&e.walkers)
	rate := hourlyWalkers / 3600 * TimeStep * atTime(&walking, now) * e.settings.Pedestrians * e.weather.walking
	k := 0
	for i := range e.city.Edges {
		for _, c := range e.city.Edges[i].Crossings {
			if chance := rate * float64(c.Activity); r.Float64() < chance && e.occupied[k] < float32(now) {
				e.occupied[k] = float32(now + walkTime)
				// Both directions of a street share one crossing.
				if reverse := e.city.Edges[i].Reverse; reverse >= 0 {
					e.occupyReverse(&e.city.Edges[i], reverse, c, float32(now+walkTime))
				}
			}
			k++
		}
	}
}

func (e *Engine) occupyReverse(edge *city.Edge, reverse int32, c city.Crossing, until float32) {
	other := &e.city.Edges[reverse]
	for k, o := range other.Crossings {
		if math.Abs(float64(o.Position+c.Position-edge.Length)) < 8 {
			e.occupied[e.firstCrossing[reverse]+int32(k)] = until
		}
	}
}
