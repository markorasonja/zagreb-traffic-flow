package routing

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestRoutePrefersCheapestWay(t *testing.T) {
	// Road 0 leads to 3 directly through slow road 1 or through fast roads 2 and 4.
	r := New([][]int{{1, 2}, {3}, {4}, {0}, {3}, {}}, []float64{1, 10, 2, 1, 2, 1})
	if got, want := r.Route(0, 3), []int{2, 4, 3}; !slices.Equal(got, want) {
		t.Errorf("route = %v, want %v", got, want)
	}
	if got := r.Route(0, 5); got != nil {
		t.Errorf("route to unreachable road = %v, want none", got)
	}
}

func TestRouteMatchesBellmanFord(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 0))
	const size = 40
	for range 50 {
		next := make([][]int, size)
		costs := make([]float64, size)
		for i := range next {
			costs[i] = 1 + random.Float64()*9
			for range 2 {
				next[i] = append(next[i], random.IntN(size))
			}
		}

		best := make([]float64, size)
		for i := range best {
			best[i] = math.Inf(1)
		}
		best[0] = 0
		for range size {
			for i := range next {
				for _, n := range next[i] {
					best[n] = min(best[n], best[i]+costs[n])
				}
			}
		}

		router := New(next, costs)
		for to := 1; to < size; to++ {
			route := router.Route(0, to)
			if route == nil {
				if !math.IsInf(best[to], 1) {
					t.Fatalf("no route to %d, want cost %v", to, best[to])
				}
				continue
			}
			total, current := 0.0, 0
			for _, road := range route {
				if !slices.Contains(next[current], road) {
					t.Fatalf("route %v contains an invalid turn", route)
				}
				total += costs[road]
				current = road
			}
			if current != to || math.Abs(total-best[to]) > 1e-9 {
				t.Fatalf("route to %d costs %v, want %v", to, total, best[to])
			}
		}
	}
}
