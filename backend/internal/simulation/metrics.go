package simulation

import "slices"

const (
	// stoppedLimit is the speed below which a vehicle counts as stopped.
	stoppedLimit = 5 / 3.6
	// delayWindow is the period in which completed trips count towards the average delay.
	delayWindow = 300.0

	sampleSteps = 100
	maxSamples  = 360
)

// Metrics describes the current traffic.
type Metrics struct {
	AverageSpeed float64
	Stopped      int
	// RecentTrips is the number of trips completed in the last five minutes.
	RecentTrips int
	// AverageDelay is the extra time of recent trips compared to driving at the
	// speed limit without stops, including the wait to enter.
	AverageDelay float64
}

// Sample is a measurement kept to show changes over time.
type Sample struct {
	Time         float64
	AverageSpeed float64
	Vehicles     int
}

type completedTrip struct {
	time  float64
	delay float64
}

// Metrics returns measurements of the current state.
func (s *Simulation) Metrics() Metrics {
	m := Metrics{RecentTrips: len(s.recentTrips)}
	for i := range s.vehicles {
		speed := s.vehicles[i].Speed
		m.AverageSpeed += speed
		if speed < stoppedLimit {
			m.Stopped++
		}
	}
	if len(s.vehicles) > 0 {
		m.AverageSpeed /= float64(len(s.vehicles))
	}
	for _, trip := range s.recentTrips {
		m.AverageDelay += trip.delay
	}
	if m.RecentTrips > 0 {
		m.AverageDelay /= float64(m.RecentTrips)
	}
	return m
}

// Samples returns measurements of the last hour, taken every ten seconds.
// The returned values are never changed later.
func (s *Simulation) Samples() []Sample {
	return s.samples
}

func (s *Simulation) updateMetrics() {
	s.recentTrips = slices.DeleteFunc(s.recentTrips, func(trip completedTrip) bool {
		return trip.time < s.Time()-delayWindow
	})
	if s.tick%sampleSteps != 0 || len(s.vehicles) == 0 {
		return
	}
	if len(s.samples) == maxSamples {
		s.samples = s.samples[1:]
	}
	s.samples = append(s.samples, Sample{
		Time:         s.Time(),
		AverageSpeed: s.Metrics().AverageSpeed,
		Vehicles:     len(s.vehicles),
	})
}

// freeTime is the duration of a trip at the speed limit without stops.
func (s *Simulation) freeTime(v *vehicleState) float64 {
	time := -v.Position / s.roads[v.road].SpeedLimit
	road := v.road
	for _, next := range v.route {
		time += s.roads[road].length / s.roads[road].SpeedLimit
		road = next
	}
	return time + v.end/s.roads[road].SpeedLimit
}
