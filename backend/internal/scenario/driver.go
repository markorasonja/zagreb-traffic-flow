package scenario

import (
	"math/rand/v2"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/simulation"
)

const (
	vehicleLength = 4.5
	variation     = 0.1
)

func randomDriver(random *rand.Rand) simulation.Driver {
	vary := func(value float64) float64 {
		return value * (1 + variation*(2*random.Float64()-1))
	}
	return simulation.Driver{
		SpeedFactor:         vary(1),
		TimeGap:             vary(1),
		MinGap:              2,
		MaxAcceleration:     1,
		ComfortDeceleration: 2,
	}
}
