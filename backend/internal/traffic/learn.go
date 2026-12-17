package traffic

import (
	"math"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

// Learn repeats the same morning and returns the travel times that drivers come to expect.
// Times from a previous call continue the learning.
func Learn(c *city.City, times []float32, rounds int, report func(round int, results Totals)) []float32 {
	const start, rush, end = 5.5 * 3600, 6.75 * 3600, 9 * 3600
	settings := DefaultSettings()
	settings.Incidents = 0
	for round := range rounds {
		e := New(c, times, settings, start, uint64(round)+1)
		if times == nil {
			times = append(times, e.freeTime...)
		}
		sums, samples := make([]float64, len(times)), 0
		for e.Time() < end {
			e.Step()
			if e.Time() >= rush && e.tick%120 == 0 {
				for i, t := range e.times {
					sums[i] += float64(t)
				}
				samples++
			}
		}
		// Later mornings change habits less.
		weight := 1 / math.Pow(float64(round)+1.5, 0.8)
		for i := range times {
			times[i] += float32((sums[i]/float64(samples) - float64(times[i])) * weight)
		}
		report(round+1, e.Totals())
	}
	return times
}
