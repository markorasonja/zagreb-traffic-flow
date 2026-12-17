// Command learn finds the travel times that drivers know from experience.
package main

import (
	"flag"
	"log"
	"os"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/traffic"
)

func main() {
	model := flag.String("model", "internal/city/zagreb.gob.gz", "file of the city model, which is updated")
	rounds := flag.Int("rounds", 12, "number of simulated mornings")
	flag.Parse()
	if err := learn(*model, *rounds); err != nil {
		log.Fatal(err)
	}
}

func learn(path string, rounds int) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	c, err := city.Read(file)
	file.Close()
	if err != nil {
		return err
	}
	c.Times = traffic.Learn(c, nil, rounds, func(round int, r traffic.Totals) {
		log.Printf("morning %d: %d trips finished, %d given up, %.0f hours on the road, mean trip %.1f min",
			round, r.Arrived, r.Abandoned, r.Spent, r.TripTime/float64(r.Arrived)/60)
	})
	if file, err = os.Create(path); err != nil {
		return err
	}
	defer file.Close()
	return c.Write(file)
}
