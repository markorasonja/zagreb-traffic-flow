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
	signRange         = 30.0
	signalRange       = 40.0
)

const (
	priorityYield = iota
	priorityLivingStreet
	priorityMinor
	priorityTertiary
	prioritySecondary
	priorityPrimary
	priorityRoundabout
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
	roads := network.LargestConnected(split(ways, nodes, points))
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
func split(ways []element, nodes map[int64]element, points map[int64]network.Point) []network.Road {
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
			segment++

			if road.Length() == 0 {
				start = i
				continue
			}
			segmentNodes := way.Nodes[start : i+1]
			if forward {
				road.Priority = priority(way.Tags, segmentNodes, nodes, points, "forward")
				road.Signal = signal(segmentNodes, nodes, points, "forward")
				roads = append(roads, road)
			}
			if backward {
				road = reverse(road)
				segmentNodes = slices.Clone(segmentNodes)
				slices.Reverse(segmentNodes)
				road.Priority = priority(way.Tags, segmentNodes, nodes, points, "backward")
				road.Signal = signal(segmentNodes, nodes, points, "backward")
				roads = append(roads, road)
			}
			start = i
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

// priority ranks a road by its type, or lowest when a stop or give way sign
// stands near its end. The nodes are given in driving direction.
func priority(tags map[string]string, ids []int64, nodes map[int64]element, points map[int64]network.Point, direction string) int {
	end := points[ids[len(ids)-1]]
	for i := len(ids) - 1; i > 0; i-- {
		point := points[ids[i]]
		if math.Hypot(point.X-end.X, point.Y-end.Y) > signRange {
			break
		}
		sign := nodes[ids[i]].Tags
		if sign["highway"] != "stop" && sign["highway"] != "give_way" {
			continue
		}
		if d := sign["direction"]; d == "" || d == "both" || d == direction {
			return priorityYield
		}
	}

	if tags["junction"] == "roundabout" || tags["junction"] == "circular" {
		return priorityRoundabout
	}
	switch tags["highway"] {
	case "living_street":
		return priorityLivingStreet
	case "tertiary", "tertiary_link":
		return priorityTertiary
	case "secondary", "secondary_link":
		return prioritySecondary
	case "motorway", "motorway_link", "trunk", "trunk_link", "primary", "primary_link":
		return priorityPrimary
	}
	return priorityMinor
}

// signal reports whether working traffic lights stand near the end of a road.
func signal(ids []int64, nodes map[int64]element, points map[int64]network.Point, direction string) bool {
	end := points[ids[len(ids)-1]]
	for _, id := range ids[1:] {
		tags := nodes[id].Tags
		distance := math.Hypot(points[id].X-end.X, points[id].Y-end.Y)
		if tags["highway"] != "traffic_signals" || distance > signalRange {
			continue
		}
		if kind := tags["traffic_signals"]; kind != "" && kind != "signal" {
			continue
		}
		if d := tags["traffic_signals:direction"]; d == "" || d == "both" || d == direction {
			return true
		}
	}
	return false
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
