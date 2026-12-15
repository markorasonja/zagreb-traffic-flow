package simulation

import "math"

type Point struct {
	X, Y float64
}

// Road is a one-way loop. The last point must match the first.
type Road struct {
	ID     string
	Points []Point
}

func (r Road) Length() float64 {
	length := 0.0
	for i := 1; i < len(r.Points); i++ {
		a, b := r.Points[i-1], r.Points[i]
		length += math.Hypot(b.X-a.X, b.Y-a.Y)
	}
	return length
}

func (r Road) closed() bool {
	return len(r.Points) > 0 && r.Points[0] == r.Points[len(r.Points)-1]
}
