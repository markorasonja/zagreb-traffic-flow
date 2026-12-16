package scenario

import (
	"bytes"
	_ "embed"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/osm"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/simulation"
)

// Data © OpenStreetMap contributors, available under the Open Database License.
//
//go:embed zagreb.json
var zagrebData []byte

// Zagreb simulates trips between random roads in the city centre.
func Zagreb(vehiclesPerHour float64, seed uint64) (*simulation.Simulation, error) {
	roads, err := osm.Read(bytes.NewReader(zagrebData))
	if err != nil {
		return nil, err
	}
	demand := simulation.Demand{
		VehiclesPerHour: vehiclesPerHour,
		VehicleLength:   vehicleLength,
		NewDriver:       randomDriver,
	}
	return simulation.New(roads, nil, demand, seed)
}
