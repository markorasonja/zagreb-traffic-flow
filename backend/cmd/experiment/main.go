// Command experiment closes every bridge under many random assumptions and saves the results.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"os"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/experiment"
)

func main() {
	variants := flag.Int("variants", 24, "number of variants")
	output := flag.String("output", "internal/experiment/results.json", "output file")
	flag.Parse()

	c, err := city.Zagreb()
	if err != nil {
		log.Fatal(err)
	}
	results := experiment.Run(c, *variants, func(v experiment.Variant) {
		log.Printf("variant %d at %.1f h, %s, demand %.2f: %.0f hours, extra %.0f, control %.0f", v.Seed, v.Hour, v.Settings.Weather, v.Settings.Demand, v.Base, v.Extra, v.Control)
	})
	data, err := json.MarshalIndent(results, "", " ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*output, append(data, '\n'), 0o644); err != nil {
		log.Fatal(err)
	}
}
