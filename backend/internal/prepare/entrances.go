package prepare

import (
	"fmt"
	"math"
	"strings"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

// Average daily traffic on roads into Zagreb.
// Source: Hrvatske ceste, Brojenje prometa na cestama Republike Hrvatske 2024.
// Entries that are not counted are estimates.
var entranceCounts = []struct {
	ref, name string
	near      city.Point
	daily     float32
	counted   bool
}{
	{"A1", "A1 Lučko", city.Point{X: -8800, Y: -9400}, 47443, true},
	{"A2", "A2 Zaprešić", city.Point{X: -12300, Y: 11600}, 25481, true},
	{"A3", "A3 Bregana", city.Point{X: -15000, Y: -2400}, 40000, false},
	{"A3", "A3 Ivanja Reka", city.Point{X: 13900, Y: -1200}, 36617, true},
	{"A4", "A4 Popovec", city.Point{X: 13900, Y: 5700}, 35000, false},
	{"A11", "A11 Velika Gorica", city.Point{X: 3800, Y: -9300}, 12000, false},
	{"D1", "Stupnik", city.Point{X: -13500, Y: -6500}, 8844, true},
	{"D1", "Pojatno", city.Point{X: -13000, Y: 9500}, 18765, true},
	{"D225", "Zaprešić", city.Point{X: -15000, Y: 4500}, 21091, true},
	{"D3", "Popovec", city.Point{X: 13900, Y: 7200}, 16686, true},
	{"D30", "Petina", city.Point{X: 8400, Y: -9400}, 28923, true},
	{"D408", "Zračna luka", city.Point{X: 7780, Y: -9400}, 6747, true},
	{"", "Velika Gorica", city.Point{X: 5885, Y: -9394}, 27614, true},
}

// addEntrances pairs the roads into and out of the area.
func (b *roadBuilder) addEntrances() string {
	c := b.city
	usable := func(e int32) bool { return c.Edges[e].Class >= city.Tertiary && !b.external[e].link }
	start := func(e int32) city.Point { return c.Edges[e].Points[0] }
	end := func(e int32) city.Point { return c.Edges[e].Points[len(c.Edges[e].Points)-1] }

	usedOut := make(map[int32]bool)
	var total, counted float32
	for _, in := range b.cutIn {
		if !usable(in) {
			continue
		}
		best, closest := int32(-1), 160.0
		for _, out := range b.cutOut {
			if d := dist(start(in), end(out)); usable(out) && !usedOut[out] && d < closest {
				best, closest = out, d
			}
		}
		if best < 0 {
			continue
		}
		// Roads that leave and return along the border count once.
		repeated := false
		for _, other := range c.Entrances {
			repeated = repeated || b.refs[other.In] == b.refs[in] && b.refs[in] != "" && dist(start(other.In), start(in)) < 2500
		}
		if repeated {
			continue
		}
		usedOut[best] = true
		e := city.Entrance{Name: c.Edges[in].Name, In: in, Out: best, Class: c.Edges[in].Class}
		switch {
		case e.Class == city.Motorway:
			e.Daily = 20000
		case e.Class >= city.Primary:
			e.Daily = 8000
		case e.Class == city.Secondary:
			e.Daily = 2500
		default:
			e.Daily = 600
		}
		nearest := math.Inf(1)
		for _, known := range entranceCounts {
			same := known.ref != "" && strings.Contains(";"+b.refs[in]+";", ";"+known.ref+";") ||
				known.ref == "" && dist(start(in), known.near) < 300
			if d := dist(start(in), known.near); same && d < 5000 && d < nearest {
				nearest = d
				e.Name, e.Daily, e.Counted = known.name, known.daily, known.counted
			}
		}
		total += e.Daily
		if e.Counted {
			counted += e.Daily
		}
		c.Entrances = append(c.Entrances, e)
	}
	return fmt.Sprintf("%d entrances with %.0f vehicles a day, %.0f of them counted", len(c.Entrances), total, counted)
}

// Road bridges over the Sava.
var bridges = []struct {
	name     string
	lat, lon float64
}{
	{"Podsusedski most", 45.8146, 15.8335},
	{"Jankomirski most", 45.7918, 15.8540},
	{"Jadranski most", 45.7837, 15.9522},
	{"Most slobode", 45.7878, 15.9796},
	{"Most mladosti", 45.7845, 16.0026},
	{"Domovinski most", 45.7710, 16.0690},
	{"Obilaznica, Ivanja Reka", 45.7860, 16.1225},
	{"Obilaznica, Zaprešić", 45.8252, 15.8202},
}

func (b *roadBuilder) addBridges() string {
	c := b.city
	var report []string
	for i, known := range bridges {
		bridge := city.Bridge{Name: known.name, Center: project(known.lat, known.lon)}
		for e := range c.Edges {
			edge := &c.Edges[e]
			if edge.Class < city.Tertiary {
				continue
			}
			over := false
			for _, way := range b.edgeWays[e] {
				over = over || b.overWater[way]
			}
			if !over {
				continue
			}
			if d, _, _ := nearestOnLine(bridge.Center, edge.Points); d < 60 {
				edge.Bridge = int8(i)
				bridge.Edges = append(bridge.Edges, int32(e))
			}
		}
		report = append(report, fmt.Sprintf("%s (%d)", bridge.Name, len(bridge.Edges)))
		c.Bridges = append(c.Bridges, bridge)
	}
	return "bridges: " + strings.Join(report, ", ")
}
