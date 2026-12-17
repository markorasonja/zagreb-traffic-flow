package prepare

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

// Map coordinates are stored as 16-bit integers in units of half a metre.
const mapUnit = 0.5

// layer is a list of polygons or lines. Parts holds the number of points of every ring or line.
// Holes follow their outline and are marked in Holes.
type layer struct {
	Name   string `json:"name"`
	Parts  int    `json:"parts"`
	Points int    `json:"points"`
	parts  []uint16
	points []int16
}

type label struct {
	Name string  `json:"name"`
	Kind string  `json:"kind"`
	X    float32 `json:"x"`
	Y    float32 `json:"y"`
	// Angle is the direction of the text in radians.
	Angle float32 `json:"angle,omitempty"`
}

func (l *layer) add(points []city.Point) {
	const limit = math.MaxInt16 * mapUnit
	if len(points) < 2 || len(points) > math.MaxUint16 {
		return
	}
	for _, p := range points {
		x := math.Max(-limit, math.Min(limit, float64(p.X)))
		y := math.Max(-limit, math.Min(limit, float64(p.Y)))
		l.points = append(l.points, int16(math.Round(x/mapUnit)), int16(math.Round(y/mapUnit)))
	}
	l.parts = append(l.parts, uint16(len(points)))
}

// simplify removes points that change a line by less than the tolerance.
func simplify(points []city.Point, tolerance float64) []city.Point {
	if len(points) < 3 {
		return points
	}
	worst, at := 0.0, 0
	ends := []city.Point{points[0], points[len(points)-1]}
	for i := 1; i < len(points)-1; i++ {
		d := dist(points[i], points[0])
		if ends[0] != ends[1] {
			d, _, _ = nearestOnLine(points[i], ends)
		}
		if d > worst {
			worst, at = d, i
		}
	}
	if worst <= tolerance {
		return ends
	}
	left := simplify(points[:at+1], tolerance)
	return append(left[:len(left)-1:len(left)-1], simplify(points[at:], tolerance)...)
}

func areaKind(tags map[string]string) string {
	switch {
	case tags["natural"] == "water" || tags["waterway"] == "riverbank":
		return "water"
	case tags["natural"] == "wood" || tags["landuse"] == "forest":
		return "forest"
	case tags["leisure"] != "" || tags["landuse"] == "cemetery":
		return "park"
	case tags["landuse"] == "grass" || tags["landuse"] == "meadow":
		return "grass"
	case tags["landuse"] == "industrial" || tags["landuse"] == "commercial" || tags["landuse"] == "retail" || tags["landuse"] == "railway":
		return "work"
	case tags["landuse"] == "residential":
		return "homes"
	}
	return ""
}

// readAreas returns map areas by kind.
func readAreas(dir string) (map[string][]polygon, error) {
	elements, err := readElements(filepath.Join(dir, "areas.json"))
	if err != nil {
		return nil, err
	}
	areas := make(map[string][]polygon)
	for _, e := range elements {
		kind := areaKind(e.Tags)
		if kind == "" {
			continue
		}
		// Outlines and holes are kept apart by their role.
		var outer, inner element
		if len(e.Geometry) > 0 {
			outer = e
		} else {
			for _, m := range e.Members {
				if m.Role == "inner" {
					inner.Members = append(inner.Members, m)
				} else {
					outer.Members = append(outer.Members, m)
				}
			}
		}
		rings := ringsOf(outer)
		holes := ringsOf(inner)
		for _, ring := range rings {
			p := newPolygon([][]city.Point{ring})
			for _, hole := range holes {
				if p.contains(hole[0]) {
					p.rings = append(p.rings, hole)
				}
			}
			areas[kind] = append(areas[kind], p)
		}
	}
	return areas, nil
}

func writeMap(dir, path string, c *city.City, areas map[string][]polygon, buildings []building) (string, error) {
	var layers []*layer
	for _, kind := range []string{"homes", "work", "grass", "park", "forest", "water"} {
		l := &layer{Name: kind}
		for _, p := range areas[kind] {
			for i, ring := range p.rings {
				ring = simplify(ring, 1.5)
				if len(ring) < 4 {
					if i == 0 {
						break
					}
					continue
				}
				l.add(ring)
				if i > 0 {
					// The highest bit marks a hole.
					l.parts[len(l.parts)-1] |= 1 << 15
				}
			}
		}
		layers = append(layers, l)
	}
	houses := &layer{Name: "buildings"}
	for _, b := range buildings {
		if area(b.outline) < 45 {
			continue
		}
		outline := simplify(append(b.outline, b.outline[0]), 0.7)
		if len(outline) >= 4 {
			houses.add(outline)
		}
	}
	layers = append(layers, houses)

	rails, err := readElements(filepath.Join(dir, "rail.json"))
	if err != nil {
		return "", err
	}
	tram, train := &layer{Name: "tram"}, &layer{Name: "train"}
	for _, e := range rails {
		if e.Tags["service"] != "" || e.Tags["tunnel"] == "yes" || len(e.Geometry) < 2 {
			continue
		}
		line := simplify(lineOf(e.Geometry), 0.5)
		if e.Tags["railway"] == "tram" {
			tram.add(line)
		} else {
			train.add(line)
		}
	}
	layers = append(layers, tram, train)

	// One line per edge, in the order of edge numbers.
	roads := &layer{Name: "roads"}
	classes := make([]uint8, 0, len(c.Edges)*4)
	for _, e := range c.Edges {
		roads.add(simplify(e.Points, 0.4))
		twoWay := uint8(0)
		if e.Offset > 0 {
			twoWay = 1
		}
		classes = append(classes, uint8(e.Class), e.Lanes, twoWay, uint8(e.Bridge+1))
	}
	moves := &layer{Name: "moves"}
	for _, m := range c.Moves {
		if m.Length > 1 {
			moves.add(simplify(m.Points, 0.4))
		}
	}
	layers = append(layers, roads, moves)

	labels, err := readLabels(dir, c)
	if err != nil {
		return "", err
	}
	header, err := json.Marshal(map[string]any{"unit": mapUnit, "layers": layers, "labels": labels, "edges": len(c.Edges)})
	if err != nil {
		return "", err
	}
	for len(header)%4 != 0 {
		header = append(header, ' ')
	}

	file, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	w := bufio.NewWriter(file)
	binary.Write(w, binary.LittleEndian, uint32(len(header)))
	w.Write(header)
	w.Write(classes)
	for _, l := range layers {
		binary.Write(w, binary.LittleEndian, l.parts)
		if len(l.parts)%2 != 0 {
			binary.Write(w, binary.LittleEndian, uint16(0))
		}
		binary.Write(w, binary.LittleEndian, l.points)
	}
	if err := w.Flush(); err != nil {
		return "", err
	}
	return fmt.Sprintf("map with %d buildings and %d labels", len(houses.parts), len(labels)), nil
}

func (l *layer) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{"name": l.Name, "parts": len(l.parts), "points": len(l.points) / 2})
}

func readLabels(dir string, c *city.City) ([]label, error) {
	places, err := readElements(filepath.Join(dir, "pois.json"))
	if err != nil {
		return nil, err
	}
	var labels []label
	for _, e := range places {
		kind := e.Tags["place"]
		if kind == "" || e.Tags["name"] == "" || e.Type != "node" {
			continue
		}
		p := project(e.Lat, e.Lon)
		labels = append(labels, label{Name: e.Tags["name"], Kind: kind, X: round(float64(p.X)), Y: round(float64(p.Y))})
	}
	for _, b := range c.Bridges {
		labels = append(labels, label{Name: b.Name, Kind: "bridge", X: b.Center.X, Y: b.Center.Y})
	}

	// Street names are repeated along long streets.
	type candidate struct {
		label
		length float32
		class  city.Class
	}
	var streets []candidate
	for _, e := range c.Edges {
		if e.Name == "" || e.Class < city.Residential || e.Length < 45 {
			continue
		}
		middle := cut(e.Points, float64(e.Length)*0.45, float64(e.Length)*0.55)
		angle := heading(middle[0], middle[len(middle)-1])
		if angle > math.Pi/2 {
			angle -= math.Pi
		} else if angle < -math.Pi/2 {
			angle += math.Pi
		}
		kind := "street"
		if e.Class >= city.Tertiary {
			kind = "road"
		}
		if e.Class >= city.Secondary {
			kind = "avenue"
		}
		streets = append(streets, candidate{label{e.Name, kind, round(float64(middle[0].X)), round(float64(middle[0].Y)), round(angle)}, e.Length, e.Class})
	}
	sort.SliceStable(streets, func(i, j int) bool { return streets[i].length > streets[j].length })
	used := make(map[string][]city.Point)
	for _, s := range streets {
		spacing := 500.0
		if s.class >= city.Secondary {
			spacing = 900
		}
		p, apart := city.Point{X: s.X, Y: s.Y}, true
		for _, other := range used[s.Name] {
			apart = apart && dist(p, other) > spacing
		}
		if apart {
			used[s.Name] = append(used[s.Name], p)
			labels = append(labels, s.label)
		}
	}
	return labels, nil
}
