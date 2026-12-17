package prepare

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

// population of the city districts from the 2021 census.
var population = map[string]float64{
	"Donji grad": 31209, "Gornji grad - Medveščak": 26423, "Trnje": 40539, "Maksimir": 47356,
	"Peščenica - Žitnjak": 53023, "Novi Zagreb - istok": 55898, "Novi Zagreb - zapad": 63917,
	"Trešnjevka - sjever": 52974, "Trešnjevka - jug": 65324, "Črnomerec": 38084,
	"Gornja Dubrava": 58255, "Donja Dubrava": 33537, "Stenjevec": 53862,
	"Podsused - Vrapče": 44910, "Podsljeme": 18974, "Sesvete": 70800, "Brezovica": 12046,
}

// Visitors per square metre of floor, relative to an office.
// These weights are assumptions, as trip counts by building are not public.
var floorActivity = map[string]float64{
	"office": 1, "commercial": 1, "retail": 2, "supermarket": 2.5, "industrial": 0.3, "warehouse": 0.2,
	"school": 0.8, "university": 1, "college": 1, "hospital": 1.2, "public": 1, "government": 1,
	"hotel": 0.5, "civic": 1, "stadium": 0.2, "train_station": 1, "kindergarten": 0.8, "mall": 2.5,
}

// Visitors of places without a known building, in equivalent square metres.
var placeActivity = map[string]float64{
	"school": 2500, "university": 8000, "college": 4000, "hospital": 25000, "clinic": 2500,
	"kindergarten": 800, "townhall": 1500, "courthouse": 3000, "marketplace": 4000,
	"theatre": 800, "cinema": 1500, "shop": 150, "office": 250,
}

// Floor area in square metres, relative to an office, from which a building has several exits.
const largeSite = 8000.0

type building struct {
	outline []city.Point
	center  city.Point
	kind    string
	floors  float64
}

const gridSize = 100.0

type cell struct{ x, y int }

func cellOf(p city.Point) cell {
	return cell{int(math.Floor(float64(p.X) / gridSize)), int(math.Floor(float64(p.Y) / gridSize))}
}

// edgeIndex finds edges near a point.
type edgeIndex struct {
	edges []city.Edge
	cells map[cell][]int32
}

func newEdgeIndex(edges []city.Edge, use func(*city.Edge) bool) *edgeIndex {
	index := &edgeIndex{edges: edges, cells: make(map[cell][]int32)}
	for i := range edges {
		if !use(&edges[i]) {
			continue
		}
		added := make(map[cell]bool)
		points := edges[i].Points
		for j := 1; j < len(points); j++ {
			steps := int(dist(points[j-1], points[j])/(gridSize/4)) + 1
			for k := 0; k <= steps; k++ {
				t := float32(k) / float32(steps)
				c := cellOf(city.Point{X: points[j-1].X + (points[j].X-points[j-1].X)*t, Y: points[j-1].Y + (points[j].Y-points[j-1].Y)*t})
				if !added[c] {
					added[c] = true
					index.cells[c] = append(index.cells[c], int32(i))
				}
			}
		}
	}
	return index
}

func (x *edgeIndex) near(p city.Point, rings int) []int32 {
	var found []int32
	c := cellOf(p)
	for dx := -rings; dx <= rings; dx++ {
		for dy := -rings; dy <= rings; dy++ {
			for _, e := range x.cells[cell{c.x + dx, c.y + dy}] {
				if !slices.Contains(found, e) {
					found = append(found, e)
				}
			}
		}
	}
	return found
}

func (x *edgeIndex) nearest(p city.Point) (int32, bool) {
	for rings := 1; rings <= 4; rings += 3 {
		best, closest := int32(-1), math.Inf(1)
		for _, e := range x.near(p, rings) {
			if d, _, _ := nearestOnLine(p, x.edges[e].Points); d < closest {
				best, closest = e, d
			}
		}
		if best >= 0 {
			return best, true
		}
	}
	return -1, false
}

func readBuildings(dir string) ([]building, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "b*.json"))
	if err != nil {
		return nil, err
	}
	seen := make(map[int64]bool)
	var buildings []building
	for _, path := range paths {
		elements, err := readElements(path)
		if err != nil {
			return nil, err
		}
		for _, e := range elements {
			if seen[e.ID] || len(e.Geometry) < 4 {
				continue
			}
			seen[e.ID] = true
			outline := lineOf(e.Geometry[:len(e.Geometry)-1])
			b := building{outline: outline, center: centroid(outline), kind: e.Tags["building"]}
			if e.Tags["shop"] == "mall" {
				b.kind = "mall"
			}
			levels, err := strconv.ParseFloat(e.Tags["building:levels"], 64)
			ground := area(outline)
			if err != nil || levels < 1 {
				switch {
				case b.kind == "apartments" || b.kind == "office" || b.kind == "hotel":
					levels = 5
				case floorActivity[b.kind] > 0 || ground < 40:
					levels = 1
				case ground < 300:
					levels = 2
				default:
					levels = 4
				}
			}
			b.floors = ground * levels
			buildings = append(buildings, b)
		}
	}
	return buildings, nil
}

// ringsOf joins the outline parts of a multipolygon.
func ringsOf(e element) [][]city.Point {
	if len(e.Geometry) > 3 {
		return [][]city.Point{lineOf(e.Geometry)}
	}
	var parts [][]coordinate
	for _, m := range e.Members {
		if m.Type == "way" && len(m.Geometry) > 1 && m.Geometry[0].Lat != 0 {
			parts = append(parts, m.Geometry)
		}
	}
	var rings [][]city.Point
	for len(parts) > 0 {
		ring := slices.Clone(parts[0])
		parts = parts[1:]
		for ring[0] != ring[len(ring)-1] {
			joined := false
			for i, part := range parts {
				part = slices.Clone(part)
				if part[len(part)-1] == ring[len(ring)-1] {
					slices.Reverse(part)
				}
				if part[0] == ring[len(ring)-1] {
					ring = append(ring, part[1:]...)
					parts = slices.Delete(parts, i, i+1)
					joined = true
					break
				}
			}
			if !joined {
				break
			}
		}
		if len(ring) > 3 {
			rings = append(rings, lineOf(ring))
		}
	}
	return rings
}

type areaOf struct {
	polygon
	name string
}

func notHome(kind string) bool {
	switch kind {
	case "garage", "garages", "shed", "roof", "church", "chapel", "cathedral", "greenhouse", "barn", "farm_auxiliary",
		"ruins", "construction", "kiosk", "service", "transformer_tower", "parking", "carport", "hut", "bunker", "sports_hall":
		return true
	}
	return floorActivity[kind] > 0
}

// buildZones spreads residents over buildings and finds where trips start and end.
func buildZones(dir string, c *city.City, buildings []building, workAreas []polygon) (string, error) {
	elements, err := readElements(filepath.Join(dir, "admin.json"))
	if err != nil {
		return "", err
	}
	var districts, committees []areaOf
	for _, e := range elements {
		a := areaOf{polygon: newPolygon(ringsOf(e))}
		if e.Tags["admin_level"] == "9" {
			a.name = strings.TrimPrefix(e.Tags["name"], "Gradska četvrt ")
			districts = append(districts, a)
		} else {
			a.name = strings.Trim(strings.TrimPrefix(e.Tags["name"], "Mjesni odbor "), `"`)
			committees = append(committees, a)
		}
	}
	sort.Slice(committees, func(i, j int) bool { return committees[i].name < committees[j].name })

	zoneIDs := make(map[string]int32)
	zoneAt := func(p city.Point) (int32, string) {
		district := ""
		for _, d := range districts {
			if d.contains(p) {
				district = d.name
				break
			}
		}
		if district == "" {
			return -1, ""
		}
		name := district
		for _, m := range committees {
			if m.contains(p) {
				name = m.name
				break
			}
		}
		key := district + "/" + name
		id, exists := zoneIDs[key]
		if !exists {
			id = int32(len(c.Zones))
			zoneIDs[key] = id
			c.Zones = append(c.Zones, city.Zone{Name: name, District: district})
		}
		return id, district
	}

	homeFloors := make(map[string]float64)
	type site struct {
		center           city.Point
		outline          []city.Point
		zone             int32
		district         string
		floors, activity float64
	}
	var sites []site
	for _, b := range buildings {
		zone, district := zoneAt(b.center)
		if zone < 0 {
			continue
		}
		s := site{center: b.center, zone: zone, district: district}
		atWork := false
		if b.kind == "yes" {
			for i := range workAreas {
				if workAreas[i].contains(b.center) {
					atWork = true
					break
				}
			}
		}
		switch {
		case floorActivity[b.kind] > 0:
			s.activity = b.floors * floorActivity[b.kind]
		case atWork:
			s.activity = b.floors * 0.4
		case !notHome(b.kind) && b.floors > 60:
			s.floors = b.floors
			homeFloors[district] += b.floors
		default:
			continue
		}
		if s.activity > largeSite {
			// Visitors do not grow with the size of malls and halls.
			s.activity = largeSite * math.Sqrt(s.activity/largeSite)
			s.outline = b.outline
		}
		sites = append(sites, s)
	}
	for name := range population {
		if homeFloors[name] == 0 {
			return "", fmt.Errorf("no homes found in district %q", name)
		}
	}

	places, err := readElements(filepath.Join(dir, "pois.json"))
	if err != nil {
		return "", err
	}
	for _, e := range places {
		kind := e.Tags["amenity"]
		if placeActivity[kind] == 0 {
			kind = ""
			if e.Tags["office"] != "" {
				kind = "office"
			}
			if e.Tags["shop"] != "" {
				kind = "shop"
			}
		}
		if kind == "" {
			continue
		}
		p := project(e.Lat, e.Lon)
		if e.Center != nil {
			p = project(e.Center.Lat, e.Center.Lon)
		}
		if zone, district := zoneAt(p); zone >= 0 {
			sites = append(sites, site{center: p, zone: zone, district: district, activity: placeActivity[kind]})
		}
	}

	index := newEdgeIndex(c.Edges, func(e *city.Edge) bool {
		return e.Class <= city.Secondary && e.Length > 20
	})
	found := make(map[int32]int)
	density := make(map[cell]float64)
	for _, s := range sites {
		people := 0.0
		if s.floors > 0 {
			people = s.floors / homeFloors[s.district] * population[s.district]
		}
		density[cellOf(s.center)] += people + s.activity/40
		edges := exits(index, s.center, s.outline)
		share := 1 / float64(len(edges))
		for _, edge := range edges {
			i, exists := found[edge]
			if !exists {
				i = len(c.Places)
				found[edge] = i
				c.Places = append(c.Places, city.Place{Edge: edge, Zone: s.zone})
			}
			c.Places[i].Homes += float32(people * share)
			c.Places[i].Activities += float32(s.activity * share)
			z := &c.Zones[c.Places[i].Zone]
			z.People += float32(people * share)
			z.Attraction += float32(s.activity * share)
		}
	}
	setPedestrians(c, density)
	addDestinations(c)

	people := 0.0
	for _, z := range c.Zones {
		people += float64(z.People)
	}
	return fmt.Sprintf("%d zones, %.0f people, %d places, %d destinations", len(c.Zones), people, len(c.Places), len(c.Destinations)), nil
}

// exits returns the roads next to a building. Large buildings have an outline and several exits.
func exits(index *edgeIndex, center city.Point, outline []city.Point) []int32 {
	var edges []int32
	for _, p := range append([]city.Point{center}, outline...) {
		if edge, ok := index.nearest(p); ok && !slices.Contains(edges, edge) {
			edges = append(edges, edge)
		}
	}
	return edges
}

// setPedestrians estimates how many people walk near every crossing.
func setPedestrians(c *city.City, density map[cell]float64) {
	nearby := func(p city.Point) float64 {
		at, sum := cellOf(p), 0.0
		for dx := -2; dx <= 2; dx++ {
			for dy := -2; dy <= 2; dy++ {
				sum += density[cell{at.x + dx, at.y + dy}]
			}
		}
		return sum
	}
	total, count := 0.0, 0
	for i := range c.Edges {
		e := &c.Edges[i]
		for j := range e.Crossings {
			p := cut(e.Points, 0, float64(e.Crossings[j].Position))
			value := nearby(p[len(p)-1])
			e.Crossings[j].Activity = float32(value)
			total += value
			count++
		}
	}
	mean := total / float64(max(count, 1))
	limit := func(value float64) float32 { return float32(math.Min(value/mean, 5)) }
	for i := range c.Edges {
		for j := range c.Edges[i].Crossings {
			c.Edges[i].Crossings[j].Activity = limit(float64(c.Edges[i].Crossings[j].Activity))
		}
	}
	for i := range c.Junctions {
		c.Junctions[i].Pedestrians = limit(nearby(c.Junctions[i].Center))
	}
}

// addDestinations picks a few important roads in every zone to represent all its places.
func addDestinations(c *city.City) {
	const spacing, perZone = 250.0, 5
	byZone := make([][]city.Place, len(c.Zones))
	for _, p := range c.Places {
		byZone[p.Zone] = append(byZone[p.Zone], p)
	}
	middle := func(e int32) city.Point {
		points := c.Edges[e].Points
		return points[len(points)/2]
	}
	for zone, places := range byZone {
		z := &c.Zones[zone]
		weight := func(p city.Place) float64 {
			return float64(p.Homes)/float64(z.People+1) + float64(p.Activities)/float64(z.Attraction+1)
		}
		sort.SliceStable(places, func(i, j int) bool { return weight(places[i]) > weight(places[j]) })
		first := len(c.Destinations)
		for _, p := range places {
			if len(c.Destinations)-first == perZone {
				break
			}
			apart := true
			for _, d := range c.Destinations[first:] {
				apart = apart && dist(middle(d.Edge), middle(p.Edge)) > spacing
			}
			if apart {
				c.Destinations = append(c.Destinations, city.Destination{
					Edge: p.Edge, Position: c.Edges[p.Edge].Length * 0.6, Zone: int32(zone),
				})
			}
		}
		var sum, x, y float64
		for _, p := range places {
			at := middle(p.Edge)
			best, closest := -1, math.Inf(1)
			for i := first; i < len(c.Destinations); i++ {
				if d := dist(middle(c.Destinations[i].Edge), at); d < closest {
					best, closest = i, d
				}
			}
			c.Destinations[best].Homes += p.Homes
			c.Destinations[best].Activities += p.Activities
			w := weight(p)
			sum, x, y = sum+w, x+float64(at.X)*w, y+float64(at.Y)*w
		}
		if sum > 0 {
			z.Center = city.Point{X: float32(x / sum), Y: float32(y / sum)}
		}
	}
}
