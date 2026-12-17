package prepare

import (
	"log"
	"os"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

// Run reads downloaded data and writes the city model and the map.
func Run(source, model, layers string) error {
	c := &city.City{}
	roads, err := buildRoads(source, c)
	if err != nil {
		return err
	}
	log.Print(roads.summary())
	log.Print(roads.addEntrances())
	log.Print(roads.addBridges())

	areas, err := readAreas(source)
	if err != nil {
		return err
	}
	buildings, err := readBuildings(source)
	if err != nil {
		return err
	}
	report, err := buildZones(source, c, buildings, areas["work"])
	if err != nil {
		return err
	}
	log.Print(report)
	if report, err = addTransit(source, c); err != nil {
		return err
	}
	log.Print(report)
	if report, err = writeMap(source, layers, c, areas, buildings); err != nil {
		return err
	}
	log.Print(report)

	file, err := os.Create(model)
	if err != nil {
		return err
	}
	defer file.Close()
	return c.Write(file)
}
