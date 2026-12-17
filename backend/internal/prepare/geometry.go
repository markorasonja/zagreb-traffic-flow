// Package prepare turns public data about Zagreb into the city model and map.
package prepare

import (
	"math"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

// Bounds of the modelled area in degrees.
const (
	minLat, maxLat = 45.720, 45.910
	minLon, maxLon = 15.785, 16.160

	centerLat, centerLon = 45.8050, 15.9800
	metresPerDegree      = 111194.93
)

func project(lat, lon float64) city.Point {
	scale := metresPerDegree * math.Cos(centerLat*math.Pi/180)
	return city.Point{X: float32((lon - centerLon) * scale), Y: float32((lat - centerLat) * metresPerDegree)}
}

func inside(lat, lon float64) bool {
	return lat >= minLat && lat <= maxLat && lon >= minLon && lon <= maxLon
}

func dist(a, b city.Point) float64 {
	return math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y))
}

func length(points []city.Point) float64 {
	total := 0.0
	for i := 1; i < len(points); i++ {
		total += dist(points[i-1], points[i])
	}
	return total
}

// heading returns the direction from a to b.
func heading(a, b city.Point) float64 {
	return math.Atan2(float64(b.Y-a.Y), float64(b.X-a.X))
}

// turnAngle returns the change from heading a to b, from -π to π.
func turnAngle(a, b float64) float64 {
	d := math.Mod(b-a, 2*math.Pi)
	switch {
	case d > math.Pi:
		return d - 2*math.Pi
	case d < -math.Pi:
		return d + 2*math.Pi
	}
	return d
}

// cut returns the part of a line between two distances from its start.
func cut(points []city.Point, from, to float64) []city.Point {
	var result []city.Point
	at := 0.0
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		step := dist(a, b)
		if step == 0 {
			continue
		}
		between := func(d float64) city.Point {
			t := float32((d - at) / step)
			return city.Point{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t}
		}
		if len(result) == 0 && at+step >= from {
			result = append(result, between(from))
		}
		if at+step >= to {
			return append(result, between(to))
		}
		if len(result) > 0 {
			result = append(result, b)
		}
		at += step
	}
	if len(result) == 1 {
		result = append(result, points[len(points)-1])
	}
	return result
}

// nearestOnLine returns the distance from p to the line and the position along it.
func nearestOnLine(p city.Point, points []city.Point) (distance, position, direction float64) {
	distance = math.Inf(1)
	at := 0.0
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		step := dist(a, b)
		if step == 0 {
			continue
		}
		dx, dy := float64(b.X-a.X)/step, float64(b.Y-a.Y)/step
		along := float64(p.X-a.X)*dx + float64(p.Y-a.Y)*dy
		along = math.Max(0, math.Min(step, along))
		d := math.Hypot(float64(p.X)-float64(a.X)-dx*along, float64(p.Y)-float64(a.Y)-dy*along)
		if d < distance {
			distance, position, direction = d, at+along, math.Atan2(dy, dx)
		}
		at += step
	}
	return distance, position, direction
}

// smooth rounds the corners of a line and keeps its ends.
func smooth(points []city.Point, rounds int) []city.Point {
	for range rounds {
		if len(points) < 3 {
			return points
		}
		result := []city.Point{points[0]}
		for i := 1; i < len(points); i++ {
			a, b := points[i-1], points[i]
			if i > 1 {
				result = append(result, city.Point{X: a.X*0.75 + b.X*0.25, Y: a.Y*0.75 + b.Y*0.25})
			}
			if i < len(points)-1 {
				result = append(result, city.Point{X: a.X*0.25 + b.X*0.75, Y: a.Y*0.25 + b.Y*0.75})
			}
		}
		points = append(result, points[len(points)-1])
	}
	return points
}

func linesCross(a, b []city.Point) bool {
	for i := 1; i < len(a); i++ {
		for j := 1; j < len(b); j++ {
			if segmentsCross(a[i-1], a[i], b[j-1], b[j]) {
				return true
			}
		}
	}
	return false
}

func segmentsCross(a, b, c, d city.Point) bool {
	side := func(p, q, r city.Point) float32 {
		return (q.X-p.X)*(r.Y-p.Y) - (q.Y-p.Y)*(r.X-p.X)
	}
	return side(a, b, c)*side(a, b, d) < 0 && side(c, d, a)*side(c, d, b) < 0
}

type polygon struct {
	rings                  [][]city.Point
	minX, minY, maxX, maxY float32
}

func newPolygon(rings [][]city.Point) polygon {
	p := polygon{rings: rings, minX: math.MaxFloat32, minY: math.MaxFloat32, maxX: -math.MaxFloat32, maxY: -math.MaxFloat32}
	for _, ring := range rings {
		for _, point := range ring {
			p.minX, p.maxX = min(p.minX, point.X), max(p.maxX, point.X)
			p.minY, p.maxY = min(p.minY, point.Y), max(p.maxY, point.Y)
		}
	}
	return p
}

func (p polygon) contains(q city.Point) bool {
	if q.X < p.minX || q.X > p.maxX || q.Y < p.minY || q.Y > p.maxY {
		return false
	}
	in := false
	for _, ring := range p.rings {
		for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
			a, b := ring[i], ring[j]
			if (a.Y > q.Y) != (b.Y > q.Y) && q.X < (b.X-a.X)*(q.Y-a.Y)/(b.Y-a.Y)+a.X {
				in = !in
			}
		}
	}
	return in
}

func area(ring []city.Point) float64 {
	sum := 0.0
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		sum += float64(ring[j].X)*float64(ring[i].Y) - float64(ring[i].X)*float64(ring[j].Y)
	}
	return math.Abs(sum) / 2
}

func centroid(points []city.Point) city.Point {
	var x, y float64
	for _, p := range points {
		x += float64(p.X)
		y += float64(p.Y)
	}
	n := float64(len(points))
	return city.Point{X: float32(x / n), Y: float32(y / n)}
}
