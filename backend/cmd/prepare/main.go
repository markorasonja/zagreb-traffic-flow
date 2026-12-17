// Command prepare builds the city model and map from downloaded data.
package main

import (
	"flag"
	"log"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/prepare"
)

func main() {
	source := flag.String("source", "data", "directory with downloaded data")
	model := flag.String("model", "internal/city/zagreb.gob.gz", "output file of the city model")
	layers := flag.String("map", "../frontend/public/map.bin", "output file of the map")
	flag.Parse()
	if err := prepare.Run(*source, *model, *layers); err != nil {
		log.Fatal(err)
	}
}
