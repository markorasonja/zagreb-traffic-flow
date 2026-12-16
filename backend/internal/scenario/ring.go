// Package scenario builds initial simulation states.
package scenario

import (
	"errors"
	"math"
	"math/rand/v2"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/network"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/simulation"
)

const (
	ringLength     = 400.0
	ringSegments   = 128
	ringSpeedLimit = 50 / 3.6
)

// Ring places vehicles evenly on a circular road.
// The seed determines the differences between drivers.
func Ring(vehicleCount int, seed uint64) (*simulation.Simulation, error) {
	if vehicleCount < 1 {
		return nil, errors.New("ring needs at least one vehicle")
	}

	road := network.Road{ID: "ring", Points: circle(), SpeedLimit: ringSpeedLimit}
	spacing := road.Length() / float64(vehicleCount)
	random := rand.New(rand.NewPCG(seed, 0))

	vehicles := make([]simulation.Vehicle, vehicleCount)
	for i := range vehicles {
		vehicles[i] = simulation.Vehicle{
			ID:       i + 1,
			RoadID:   road.ID,
			Position: float64(i) * spacing,
			Length:   vehicleLength,
			Driver:   randomDriver(random),
		}
	}
	return simulation.New([]network.Road{road}, vehicles, simulation.Demand{}, seed)
}

func circle() []network.Point {
	radius := ringLength / (2 * math.Pi)
	points := make([]network.Point, ringSegments+1)
	for i := range ringSegments {
		angle := 2 * math.Pi * float64(i) / ringSegments
		points[i] = network.Point{X: radius * math.Cos(angle), Y: radius * math.Sin(angle)}
	}
	points[ringSegments] = points[0]
	return points
}
