// Package osm converts OpenStreetMap data into a road network.
package osm

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/network"
)

const (
	earthRadius       = 6371000.0
	defaultSpeed      = 50
	livingStreetSpeed = 10
)

type element struct {
	Type  string            `json:"type"`
	ID    int64             `json:"id"`
	Lat   float64           `json:"lat"`
	Lon   float64           `json:"lon"`
	Nodes []int64           `json:"nodes"`
	Tags  map[string]string `json:"tags"`
}

// Read builds a network from Overpass JSON.
// Only roads open to cars and reachable from each other are kept.
func Read(r io.Reader) ([]network.Road, error) {
	var data struct {
		Elements []element `json:"elements"`
	}
	if err := json.NewDecoder(r).Decode(&data); err != nil {
		return nil, fmt.Errorf("decode OSM data: %w", err)
	}

	nodes := make(map[int64]element)
	var ways []element
	for _, e := range data.Elements {
		switch {
		case e.Type == "node":
			nodes[e.ID] = e
		case e.Type == "way" && openToCars(e.Tags):
			ways = append(ways, e)
		}
	}

	points, err := project(ways, nodes)
	if err != nil {
		return nil, err
	}
	roads := network.LargestConnected(split(ways, points))
	if len(roads) == 0 {
		return nil, fmt.Errorf("OSM data has no connected roads")
	}
	return roads, nil
}

// openToCars uses the most specific access tag that is present.
func openToCars(tags map[string]string) bool {
	switch tags["highway"] {
	case "motorway", "motorway_link", "trunk", "trunk_link", "primary", "primary_link",
		"secondary", "secondary_link", "tertiary", "tertiary_link",
		"unclassified", "residential", "living_street":
	default:
		return false
	}
	for _, key := range []string{"motorcar", "motor_vehicle", "vehicle", "access"} {
		if value, exists := tags[key]; exists {
			return slices.Contains([]string{"yes", "permissive", "designated", "destination"}, value)
		}
	}
	return true
}

// project converts coordinates to metres from the centre of the given ways.
func project(ways []element, nodes map[int64]element) (map[int64]network.Point, error) {
	minLat, maxLat := math.Inf(1), math.Inf(-1)
	minLon, maxLon := math.Inf(1), math.Inf(-1)
	for _, way := range ways {
		for _, id := range way.Nodes {
			node, exists := nodes[id]
			if !exists {
				return nil, fmt.Errorf("way %d uses missing node %d", way.ID, id)
			}
			minLat, maxLat = min(minLat, node.Lat), max(maxLat, node.Lat)
			minLon, maxLon = min(minLon, node.Lon), max(maxLon, node.Lon)
		}
	}

	centerLat, centerLon := (minLat+maxLat)/2, (minLon+maxLon)/2
	metresPerDegree := earthRadius * math.Pi / 180
	lonScale := metresPerDegree * math.Cos(centerLat*math.Pi/180)

	points := make(map[int64]network.Point)
	for _, way := range ways {
		for _, id := range way.Nodes {
			points[id] = network.Point{
				X: (nodes[id].Lon - centerLon) * lonScale,
				Y: (nodes[id].Lat - centerLat) * metresPerDegree,
			}
		}
	}
	return points, nil
}

// split cuts ways at shared nodes and creates one road per driving direction.
func split(ways []element, points map[int64]network.Point) []network.Road {
	uses := make(map[int64]int)
	for _, way := range ways {
		for _, id := range way.Nodes {
			uses[id]++
		}
	}

	var roads []network.Road
	for _, way := range ways {
		forward, backward := directions(way.Tags)
		start, segment := 0, 0
		for i := 1; i < len(way.Nodes); i++ {
			if uses[way.Nodes[i]] == 1 && i < len(way.Nodes)-1 {
				continue
			}
			road := network.Road{
				ID:         fmt.Sprintf("%d-%d", way.ID, segment),
				From:       network.NodeID(way.Nodes[start]),
				To:         network.NodeID(way.Nodes[i]),
				SpeedLimit: speedLimit(way.Tags),
			}
			for _, id := range way.Nodes[start : i+1] {
				road.Points = append(road.Points, points[id])
			}
			start = i
			segment++

			if road.Length() == 0 {
				continue
			}
			if forward {
				roads = append(roads, road)
			}
			if backward {
				roads = append(roads, reverse(road))
			}
		}
	}
	return roads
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
	oneWay := tags["highway"] == "motorway" ||
		tags["junction"] == "roundabout" || tags["junction"] == "circular"
	return true, !oneWay
}

func reverse(r network.Road) network.Road {
	r.ID += "r"
	r.From, r.To = r.To, r.From
	r.Points = slices.Clone(r.Points)
	slices.Reverse(r.Points)
	return r
}

func speedLimit(tags map[string]string) float64 {
	kmh, err := strconv.Atoi(tags["maxspeed"])
	if err != nil || kmh <= 0 {
		kmh = defaultSpeed
		if tags["highway"] == "living_street" {
			kmh = livingStreetSpeed
		}
	}
	return float64(kmh) / 3.6
}
