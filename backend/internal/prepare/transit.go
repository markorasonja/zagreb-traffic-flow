package prepare

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

// eachRow reads a timetable file and passes values in the order of the named columns.
func eachRow(path string, columns []string, use func([]string)) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	r := csv.NewReader(file)
	r.ReuseRecord = true
	header, err := r.Read()
	if err != nil {
		return err
	}
	order := make([]int, len(columns))
	for i, name := range columns {
		order[i] = -1
		for j, title := range header {
			if strings.TrimLeft(title, "\ufeff") == name {
				order[i] = j
			}
		}
		if order[i] < 0 {
			return fmt.Errorf("%s has no column %s", path, name)
		}
	}
	values := make([]string, len(columns))
	for {
		row, err := r.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		for i, j := range order {
			values[i] = strings.Clone(row[j])
		}
		use(values)
	}
}

func seconds(value string) int32 {
	var h, m, s int32
	fmt.Sscanf(value, "%d:%d:%d", &h, &m, &s)
	return h*3600 + m*60 + s
}

type stopTime struct {
	sequence  int
	stop      string
	departure int32
}

// addTransit reads the ZET timetable for the service with the most journeys on working days.
func addTransit(dir string, c *city.City) (string, error) {
	dir = filepath.Join(dir, "gtfs")
	journeys := make(map[string]int)
	days := make(map[string]int)
	if err := eachRow(filepath.Join(dir, "trips.txt"), []string{"service_id"}, func(v []string) { journeys[v[0]]++ }); err != nil {
		return "", err
	}
	if err := eachRow(filepath.Join(dir, "calendar_dates.txt"), []string{"service_id"}, func(v []string) { days[v[0]]++ }); err != nil {
		return "", err
	}
	service := ""
	for id, count := range days {
		if count > days[service] || count == days[service] && journeys[id] > journeys[service] {
			service = id
		}
	}

	lines := make(map[string]int32)
	err := eachRow(filepath.Join(dir, "routes.txt"), []string{"route_id", "route_short_name", "route_type"}, func(v []string) {
		lines[v[0]] = int32(len(c.Lines))
		c.Lines = append(c.Lines, city.Line{Name: v[1], Tram: v[2] == "0"})
	})
	if err != nil {
		return "", err
	}
	type trip struct {
		line  int32
		shape string
		times []stopTime
	}
	trips := make(map[string]*trip)
	err = eachRow(filepath.Join(dir, "trips.txt"), []string{"trip_id", "route_id", "service_id", "shape_id"}, func(v []string) {
		if v[2] == service {
			trips[v[0]] = &trip{line: lines[v[1]], shape: v[3]}
		}
	})
	if err != nil {
		return "", err
	}
	err = eachRow(filepath.Join(dir, "stop_times.txt"), []string{"trip_id", "stop_sequence", "stop_id", "departure_time"}, func(v []string) {
		if t := trips[v[0]]; t != nil {
			sequence, _ := strconv.Atoi(v[1])
			t.times = append(t.times, stopTime{sequence, v[2], seconds(v[3])})
		}
	})
	if err != nil {
		return "", err
	}
	type stop struct {
		name string
		at   city.Point
	}
	stops := make(map[string]stop)
	err = eachRow(filepath.Join(dir, "stops.txt"), []string{"stop_id", "stop_name", "stop_lat", "stop_lon"}, func(v []string) {
		lat, _ := strconv.ParseFloat(v[2], 64)
		lon, _ := strconv.ParseFloat(v[3], 64)
		stops[v[0]] = stop{v[1], project(lat, lon)}
	})
	if err != nil {
		return "", err
	}
	shapes := make(map[string][]city.Point)
	order := make(map[string]int)
	err = eachRow(filepath.Join(dir, "shapes.txt"), []string{"shape_id", "shape_pt_sequence", "shape_pt_lat", "shape_pt_lon"}, func(v []string) {
		sequence, _ := strconv.Atoi(v[1])
		if sequence < order[v[0]] {
			return
		}
		order[v[0]] = sequence
		lat, _ := strconv.ParseFloat(v[2], 64)
		lon, _ := strconv.ParseFloat(v[3], 64)
		p := project(lat, lon)
		if line := shapes[v[0]]; len(line) == 0 || dist(line[len(line)-1], p) > 0.5 {
			shapes[v[0]] = append(line, p)
		}
	})
	if err != nil {
		return "", err
	}

	index := newEdgeIndex(c.Edges, func(e *city.Edge) bool { return e.Class < city.Motorway })
	ids := make([]string, 0, len(trips))
	for id := range trips {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	patterns := make(map[string]int32)
	matched, total := 0.0, 0.0
	for _, id := range ids {
		t := trips[id]
		sort.Slice(t.times, func(i, j int) bool { return t.times[i].sequence < t.times[j].sequence })
		if len(t.times) < 2 || len(shapes[t.shape]) < 2 {
			continue
		}
		key := fmt.Sprint(t.line, t.shape)
		for _, st := range t.times {
			key += "," + st.stop
		}
		pattern, exists := patterns[key]
		if !exists {
			p := city.Pattern{Line: t.line, Points: shapes[t.shape]}
			at := 0.0
			for i := range p.Points {
				if i > 0 {
					at += dist(p.Points[i-1], p.Points[i])
				}
				p.Distances = append(p.Distances, float32(at))
			}
			from := 0.0
			for _, st := range t.times {
				s := stops[st.stop]
				from = stopPosition(p.Points, s.at, from, at)
				p.Stops = append(p.Stops, float32(from))
				p.StopNames = append(p.StopNames, s.name)
			}
			p.Spans = matchPath(c, index, p.Points, c.Lines[t.line].Tram)
			for _, s := range p.Spans {
				matched += float64(s.End - s.Start)
			}
			total += at
			pattern = int32(len(c.Patterns))
			patterns[key] = pattern
			c.Patterns = append(c.Patterns, p)
		}
		run := city.Run{Pattern: pattern}
		for _, st := range t.times {
			run.Departures = append(run.Departures, st.departure)
		}
		c.Runs = append(c.Runs, run)
	}
	sort.SliceStable(c.Runs, func(i, j int) bool { return c.Runs[i].Departures[0] < c.Runs[j].Departures[0] })
	return fmt.Sprintf("%d lines, %d paths, %d journeys, %.0f%% of paths follow roads",
		len(c.Lines), len(c.Patterns), len(c.Runs), 100*matched/total), nil
}

// stopPosition finds the first good place for a stop after the previous one.
func stopPosition(path []city.Point, stop city.Point, from, total float64) float64 {
	best, closest := from, math.Inf(1)
	at := 0.0
	for i := 1; i < len(path); i++ {
		step := dist(path[i-1], path[i])
		if at+step > from && at < from+3000 {
			d, along, _ := nearestOnLine(stop, path[i-1:i+1])
			position := math.Max(from, at+along)
			// Later positions must be clearly better, as paths can return to the same street.
			if d+(position-from)*0.01 < closest {
				best, closest = position, d+(position-from)*0.01
			}
		}
		at += step
	}
	return math.Min(best, total)
}

// matchPath finds the road edges along a path.
func matchPath(c *city.City, index *edgeIndex, path []city.Point, tram bool) []city.Span {
	const spacing = 8.0
	reach := 16.0
	if tram {
		reach = 14
	}
	var spans []city.Span
	previous := int32(-1)
	follows := func(a, b int32) bool {
		if a < 0 {
			return false
		}
		e := c.Edges[a]
		for _, m := range c.Moves[e.FirstMove : e.FirstMove+e.MoveCount] {
			if m.To == b {
				return true
			}
		}
		return false
	}
	at := 0.0
	for i := 1; i < len(path); i++ {
		a, b := path[i-1], path[i]
		step := dist(a, b)
		direction := heading(a, b)
		for d := 0.0; d < step; d += spacing {
			t := float32(d / step)
			p := city.Point{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t}
			best, score := int32(-1), math.Inf(1)
			var position, distance float64
			for _, e := range index.near(p, 1) {
				gap, along, way := nearestOnLine(p, c.Edges[e].Points)
				if gap > reach || math.Abs(turnAngle(direction, way)) > 0.6 {
					continue
				}
				value := gap - float64(c.Edges[e].Class)*0.5
				switch {
				case e == previous:
					value -= 8
				case follows(previous, e):
					value -= 5
				}
				if value < score {
					best, score, position, distance = e, value, along, gap
				}
			}
			previous = best
			if best < 0 {
				continue
			}
			if n := len(spans); n > 0 && spans[n-1].Edge == best && float64(spans[n-1].End) > at+d-spacing*3 && position >= float64(spans[n-1].EdgeEnd) {
				spans[n-1].End, spans[n-1].EdgeEnd = float32(at+d), float32(position)
				continue
			}
			// Trams share the road where it has one lane per direction.
			shared := !tram || distance < 4.5 && c.Edges[best].Lanes == 1
			spans = append(spans, city.Span{
				Start: float32(at + d), End: float32(at + d), Edge: best,
				EdgeStart: float32(position), EdgeEnd: float32(position), Shared: shared,
			})
		}
		at += step
	}
	kept := spans[:0]
	for _, s := range spans {
		if s.End-s.Start > 10 {
			kept = append(kept, s)
		}
	}
	return kept
}
