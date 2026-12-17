package traffic

import "slices"

const sampleInterval = 60.0

// counters collect results since the start.
type counters struct {
	started, arrived, abandoned, towed int
	crashes, breakdowns                int

	tripTime, delay, distance float64
	// spent is the total time of all vehicles, including those waiting to join.
	spent float64

	transitLate float64
	transitRuns int

	bridges []int
	recent  recent
}

// recent holds values for the sample being collected.
type recent struct {
	arrived, transit      int
	tripTime, delay, late float64
	distance, driving     float64
	bridges               []int
}

// Sample describes traffic in one minute.
type Sample struct {
	Time     float64 `json:"time"`
	Vehicles int     `json:"vehicles"`
	Waiting  int     `json:"waiting"`
	Stopped  int     `json:"stopped"`
	// Speed is the mean speed of vehicles in km/h.
	Speed float64 `json:"speed"`
	// Trip and Delay are the mean duration and time lost in seconds of finished trips.
	Trip    float64 `json:"trip"`
	Delay   float64 `json:"delay"`
	Arrived int     `json:"arrived"`
	// Late is the mean delay of trams and buses in seconds.
	Late float64 `json:"late"`
	// Spent is the total time of all vehicles since the start in hours.
	Spent   float64 `json:"spent"`
	Bridges []int   `json:"bridges"`
}

// Totals are results since the start.
type Totals struct {
	Started    int     `json:"started"`
	Arrived    int     `json:"arrived"`
	Abandoned  int     `json:"abandoned"`
	Towed      int     `json:"towed"`
	Crashes    int     `json:"crashes"`
	Breakdowns int     `json:"breakdowns"`
	Spent      float64 `json:"spent"`
	Distance   float64 `json:"distance"`
	TripTime   float64 `json:"tripTime"`
	Bridges    []int   `json:"bridges"`
}

func newCounters(bridges int) counters {
	return counters{bridges: make([]int, bridges), recent: recent{bridges: make([]int, bridges)}}
}

func (c counters) clone() counters {
	c.bridges = slices.Clone(c.bridges)
	c.recent.bridges = slices.Clone(c.recent.bridges)
	return c
}

func (c *counters) arrive(v *vehicle, now float64) {
	time := now - float64(v.created)
	delay := max(time-float64(v.freeTime), 0)
	c.arrived++
	c.tripTime += time
	c.delay += delay
	c.recent.arrived++
	c.recent.tripTime += time
	c.recent.delay += delay
}

func (c *counters) cross(bridge int) {
	c.bridges[bridge]++
	c.recent.bridges[bridge]++
}

func (c *counters) late(seconds float32) {
	c.transitRuns++
	c.transitLate += float64(seconds)
	c.recent.transit++
	c.recent.late += float64(seconds)
}

// onRoad returns the number of vehicles on the roads.
func (e *Engine) onRoad() int { return len(e.vehicles) - len(e.free) }

func (e *Engine) updateMetrics(now, distance float64) {
	m := &e.metrics
	driving := float64(e.onRoad()) * TimeStep
	spent := driving + float64(len(e.waiting))*TimeStep
	m.distance += distance
	m.spent += spent
	m.recent.distance += distance
	m.recent.driving += driving
	if e.tick%int64(sampleInterval/TimeStep) != 0 {
		return
	}
	stopped := 0
	for i := range e.vehicles {
		if e.vehicles[i].alive && e.vehicles[i].speed < 0.5 {
			stopped++
		}
	}
	mean := func(sum float64, n int) float64 { return sum / float64(max(n, 1)) }
	r := &m.recent
	s := Sample{
		Time: now, Vehicles: e.onRoad(), Waiting: len(e.waiting), Stopped: stopped,
		Trip: mean(r.tripTime, r.arrived), Delay: mean(r.delay, r.arrived), Arrived: r.arrived,
		Late: mean(r.late, r.transit), Spent: m.spent / 3600, Bridges: slices.Clone(r.bridges),
	}
	if r.driving > 0 {
		s.Speed = r.distance / r.driving * 3.6
	}
	e.samples = append(e.samples, s)
	bridges := r.bridges
	clear(bridges)
	*r = recent{bridges: bridges}
}

// Samples returns one sample per simulated minute. The result must not be changed.
func (e *Engine) Samples() []Sample { return e.samples }

func (e *Engine) Totals() Totals {
	m := &e.metrics
	return Totals{
		Started: m.started, Arrived: m.arrived, Abandoned: m.abandoned, Towed: m.towed,
		Crashes: m.crashes, Breakdowns: m.breakdowns, Spent: m.spent / 3600,
		Distance: m.distance / 1000, TripTime: m.tripTime, Bridges: slices.Clone(m.bridges),
	}
}
