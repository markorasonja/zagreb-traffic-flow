package traffic

import "math"

type Weather string

const (
	Dry  Weather = "dry"
	Rain Weather = "rain"
	Snow Weather = "snow"
	Fog  Weather = "fog"
)

// Settings are the assumptions a user can change. A factor of 1 is a usual working day.
type Settings struct {
	Demand      float64 `json:"demand"`
	Weather     Weather `json:"weather"`
	Pedestrians float64 `json:"pedestrians"`
	Incidents   float64 `json:"incidents"`
	// Transit is false when trams and buses do not run and some passengers drive instead.
	Transit bool `json:"transit"`
	// Cycle is the length of a traffic light cycle in seconds.
	Cycle float64 `json:"cycle"`
	// Informed is the share of drivers who follow live traffic information.
	Informed float64 `json:"informed"`
	// Caution scales the distance drivers keep.
	Caution float64 `json:"caution"`
}

func DefaultSettings() Settings {
	return Settings{Demand: 1, Weather: Dry, Pedestrians: 1, Incidents: 1, Transit: true, Cycle: 90, Informed: 0.4, Caution: 1}
}

// Limited returns settings within the supported ranges.
func (s Settings) Limited() Settings {
	limit := func(value, low, high float64) float64 {
		if math.IsNaN(value) {
			return low
		}
		return math.Max(low, math.Min(high, value))
	}
	s.Demand = limit(s.Demand, 0, 2)
	s.Pedestrians = limit(s.Pedestrians, 0, 4)
	s.Incidents = limit(s.Incidents, 0, 10)
	s.Cycle = limit(s.Cycle, 40, 180)
	s.Informed = limit(s.Informed, 0, 1)
	s.Caution = limit(s.Caution, 0.6, 1.8)
	if _, known := conditions[s.Weather]; !known {
		s.Weather = Dry
	}
	return s
}

// condition describes how weather changes driving. The values are assumptions.
type condition struct {
	speed, gap, acceleration, crashes, walking float64
}

var conditions = map[Weather]condition{
	Dry:  {speed: 1, gap: 1, acceleration: 1, crashes: 1, walking: 1},
	Rain: {speed: 0.9, gap: 1.15, acceleration: 0.85, crashes: 2, walking: 0.6},
	Snow: {speed: 0.65, gap: 1.5, acceleration: 0.5, crashes: 4, walking: 0.5},
	Fog:  {speed: 0.75, gap: 1.35, acceleration: 0.9, crashes: 2, walking: 0.8},
}

// Share of daily traffic by hour. Traffic counts give 19.2 % between 6 and 9 o'clock;
// the rest of the shape is an assumption.
var hourly = normalised([24]float64{
	0.9, 0.5, 0.3, 0.3, 0.6, 1.8, 5.0, 7.4, 6.8, 5.5, 5.3, 5.4,
	5.6, 5.8, 6.5, 7.5, 7.7, 6.8, 5.5, 4.5, 3.5, 2.8, 2.4, 1.6,
})

// Share of trips that lead away from home and into the city. The rest lead back.
var outward = [24]float64{
	0.2, 0.2, 0.3, 0.5, 0.8, 0.88, 0.88, 0.84, 0.76, 0.66, 0.58, 0.52,
	0.48, 0.45, 0.38, 0.27, 0.24, 0.28, 0.35, 0.35, 0.28, 0.2, 0.18, 0.18,
}

// Pedestrians on the streets by hour, relative to the busiest time.
var walking = [24]float64{
	0.05, 0.03, 0.02, 0.02, 0.04, 0.15, 0.45, 0.85, 0.8, 0.7, 0.75, 0.8,
	0.9, 0.85, 0.9, 1, 1, 0.95, 0.85, 0.65, 0.45, 0.3, 0.2, 0.1,
}

func normalised(values [24]float64) [24]float64 {
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	for i := range values {
		values[i] /= sum
	}
	return values
}

// atTime interpolates hourly values.
func atTime(values *[24]float64, seconds float64) float64 {
	hour := math.Mod(seconds/3600-0.5+24, 24)
	i := int(hour)
	t := hour - float64(i)
	return values[i%24]*(1-t) + values[(i+1)%24]*t
}
