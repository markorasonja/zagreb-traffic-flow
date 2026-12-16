package scenario

import (
	"bytes"
	_ "embed"
	"fmt"
	"math/rand/v2"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/network"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/osm"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/simulation"
)

const startSpacing = 15.0

// Data © OpenStreetMap contributors, available under the Open Database License.
//
//go:embed zagreb.json
var zagrebData []byte

// Zagreb places vehicles at random positions in the city centre.
// The seed determines the positions, drivers and turns.
func Zagreb(vehicleCount int, seed uint64) (*simulation.Simulation, error) {
	roads, err := osm.Read(bytes.NewReader(zagrebData))
	if err != nil {
		return nil, err
	}

	random := rand.New(rand.NewPCG(seed, 0))
	vehicles := startPositions(roads)
	if vehicleCount < 0 || vehicleCount > len(vehicles) {
		return nil, fmt.Errorf("zagreb supports 0 to %d vehicles", len(vehicles))
	}
	random.Shuffle(len(vehicles), func(i, j int) {
		vehicles[i], vehicles[j] = vehicles[j], vehicles[i]
	})
	vehicles = vehicles[:vehicleCount]
	for i := range vehicles {
		vehicles[i].ID = i + 1
		vehicles[i].Driver = randomDriver(random)
	}
	return simulation.New(roads, vehicles, seed)
}

// startPositions spreads possible vehicles evenly along every road.
func startPositions(roads []network.Road) []simulation.Vehicle {
	var vehicles []simulation.Vehicle
	for _, r := range roads {
		length := r.Length()
		for position := startSpacing / 2; position < length; position += startSpacing {
			vehicles = append(vehicles, simulation.Vehicle{
				RoadID:   r.ID,
				Position: position,
				Length:   vehicleLength,
			})
		}
	}
	return vehicles
}
