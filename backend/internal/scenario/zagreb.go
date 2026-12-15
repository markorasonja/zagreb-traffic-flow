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

// Zagreb contains the roads of the city centre without vehicles.
func Zagreb() (*simulation.Simulation, error) {
	roads, err := osm.Read(bytes.NewReader(zagrebData))
	if err != nil {
		return nil, err
	}
	return simulation.New(roads, nil)
}
