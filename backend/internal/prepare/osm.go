package prepare

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

type coordinate struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type member struct {
	Type     string       `json:"type"`
	Ref      int64        `json:"ref"`
	Role     string       `json:"role"`
	Geometry []coordinate `json:"geometry"`
}

type element struct {
	Type     string            `json:"type"`
	ID       int64             `json:"id"`
	Lat      float64           `json:"lat"`
	Lon      float64           `json:"lon"`
	Center   *coordinate       `json:"center"`
	Nodes    []int64           `json:"nodes"`
	Geometry []coordinate      `json:"geometry"`
	Members  []member          `json:"members"`
	Tags     map[string]string `json:"tags"`
}

func readElements(path string) ([]element, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file struct {
		Elements []element `json:"elements"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return file.Elements, nil
}

// openToCars uses the most specific access tag that is present.
func openToCars(tags map[string]string) bool {
	if tags["area"] == "yes" {
		return false
	}
	for _, key := range []string{"motorcar", "motor_vehicle", "vehicle", "access"} {
		if value, exists := tags[key]; exists {
			return slices.Contains([]string{"yes", "permissive", "designated", "destination"}, value)
		}
	}
	return true
}

func roadClass(tags map[string]string) city.Class {
	switch strings.TrimSuffix(tags["highway"], "_link") {
	case "motorway":
		return city.Motorway
	case "trunk":
		return city.Trunk
	case "primary":
		return city.Primary
	case "secondary":
		return city.Secondary
	case "tertiary":
		return city.Tertiary
	case "unclassified":
		return city.Unclassified
	case "living_street":
		return city.LivingStreet
	}
	return city.Residential
}

func isLink(tags map[string]string) bool {
	return strings.HasSuffix(tags["highway"], "_link")
}

func isRoundabout(tags map[string]string) bool {
	return tags["junction"] == "roundabout" || tags["junction"] == "circular"
}

func directions(tags map[string]string) (forward, backward bool) {
	switch tags["oneway"] {
	case "yes", "true", "1":
		return true, false
	case "-1", "reverse":
		return false, true
	case "no", "false", "0":
		return true, true
	}
	oneWay := roadClass(tags) == city.Motorway || isRoundabout(tags)
	return true, !oneWay
}

// speedLimit returns the limit, or a usual speed where no limit is known.
func speedLimit(tags map[string]string) float64 {
	if kmh, err := strconv.Atoi(tags["maxspeed"]); err == nil && kmh > 0 {
		return float64(kmh) / 3.6
	}
	switch class := roadClass(tags); {
	case tags["highway"] == "motorway":
		return 110 / 3.6
	case class == city.Motorway || class == city.Trunk:
		return 60 / 3.6
	case class == city.LivingStreet:
		return 10 / 3.6
	case class == city.Residential:
		return 40 / 3.6
	}
	return 50 / 3.6
}

func laneCount(tags map[string]string, direction string) int {
	if n, err := strconv.Atoi(tags["lanes:"+direction]); err == nil && n > 0 {
		return min(n, 6)
	}
	forward, backward := directions(tags)
	n, err := strconv.Atoi(tags["lanes"])
	if err != nil || n < 1 {
		if tags["highway"] == "motorway" {
			return 2
		}
		return 1
	}
	if forward && backward {
		n /= 2
	}
	return max(1, min(n, 6))
}

// turnLanes returns the marked directions of every lane from left to right.
func turnLanes(tags map[string]string, direction string) []string {
	value := tags["turn:lanes:"+direction]
	if value == "" {
		value = tags["turn:lanes"]
	}
	if value == "" {
		return nil
	}
	return strings.Split(value, "|")
}

func matches(tag, direction string) bool {
	return tag == "" || tag == "both" || tag == direction
}

func isSignal(tags map[string]string, direction string) bool {
	if tags["highway"] != "traffic_signals" {
		return false
	}
	switch tags["traffic_signals"] {
	case "blink_mode", "emergency", "level_crossing":
		return false
	}
	return matches(tags["traffic_signals:direction"], direction)
}

func isYieldSign(tags map[string]string, direction string) bool {
	return (tags["highway"] == "stop" || tags["highway"] == "give_way") && matches(tags["direction"], direction)
}

func isCrossing(tags map[string]string) bool {
	return tags["highway"] == "crossing" && tags["crossing"] != "traffic_signals" && tags["crossing"] != "unmarked"
}

type turnRule struct {
	to   int64
	only bool
}

type turnKey struct {
	way, node int64
}

// readTurnRules returns turn restrictions that apply to cars.
func readTurnRules(path string) (map[turnKey][]turnRule, error) {
	elements, err := readElements(path)
	if err != nil {
		return nil, err
	}
	rules := make(map[turnKey][]turnRule)
	for _, e := range elements {
		kind := e.Tags["restriction"]
		if kind == "" || strings.Contains(e.Tags["except"], "motorcar") {
			continue
		}
		var from, to, via int64
		for _, m := range e.Members {
			switch {
			case m.Role == "from":
				from = m.Ref
			case m.Role == "to":
				to = m.Ref
			case m.Role == "via" && m.Type == "node":
				via = m.Ref
			}
		}
		if from == 0 || to == 0 || via == 0 {
			continue
		}
		key := turnKey{from, via}
		rules[key] = append(rules[key], turnRule{to: to, only: strings.HasPrefix(kind, "only_")})
	}
	return rules, nil
}

func lineOf(points []coordinate) []city.Point {
	line := make([]city.Point, len(points))
	for i, p := range points {
		line[i] = project(p.Lat, p.Lon)
	}
	return line
}

func round(value float64) float32 {
	return float32(math.Round(value*100) / 100)
}
