package simulation

import "math"

// Light is the current colour of a traffic light.
type Light string

const (
	Green  Light = "green"
	Yellow Light = "yellow"
	Red    Light = "red"
)

// Signal is a traffic light at the stop line of a road.
type Signal struct {
	RoadID   string
	Position float64
	Light    Light
}

// Every intersection with traffic lights has two phases of equal length.
const (
	greenSteps  = 300
	yellowSteps = 30
	redSteps    = 20
	phaseSteps  = greenSteps + yellowSteps + redSteps
	cycleSteps  = 2 * phaseSteps
)

const (
	// signalRange is the largest distance from a light to the intersection it controls.
	signalRange = 40.0
	// Intersections joined by a road up to groupRange long change lights together.
	groupRange = 40.0
)

// addSignals finds intersections with traffic lights and assigns phases to their roads.
func (s *Simulation) addSignals() {
	controlled := make([]bool, len(s.crossing))
	for i := range s.roads {
		if !s.roads[i].Signal {
			continue
		}
		if road, found := s.nextJunction(i); found {
			controlled[s.roads[road].endNode] = true
		}
	}

	incoming := make([][]int, len(s.crossing))
	for i, r := range s.roads {
		incoming[r.endNode] = append(incoming[r.endNode], i)
	}
	grouped := make([]bool, len(s.crossing))
	for node := range s.crossing {
		if controlled[node] && !grouped[node] {
			s.setPhases(s.signalGroup(node, incoming, controlled, grouped))
		}
	}
}

// nextJunction follows a road without side roads to the intersection ahead.
func (s *Simulation) nextJunction(road int) (int, bool) {
	for distance := 0.0; distance <= signalRange; distance += s.roads[road].length {
		if s.roads[road].junction {
			return road, true
		}
		if len(s.roads[road].next) != 1 {
			break
		}
		road = s.roads[road].next[0]
	}
	return 0, false
}

// signalGroup returns the roads leading to a node and to controlled nodes close to it.
func (s *Simulation) signalGroup(node int, incoming [][]int, controlled, grouped []bool) []int {
	var roads []int
	grouped[node] = true
	for queue := []int{node}; len(queue) > 0; queue = queue[1:] {
		roads = append(roads, incoming[queue[0]]...)
		for _, r := range s.roads {
			other := r.endNode
			if other == queue[0] {
				other = r.startNode
			} else if r.startNode != queue[0] {
				continue
			}
			if r.length <= groupRange && controlled[other] && !grouped[other] {
				grouped[other] = true
				queue = append(queue, other)
			}
		}
	}
	return roads
}

// setPhases gives the first phase to the most important road and roads in line with it.
func (s *Simulation) setPhases(roads []int) {
	main := roads[0]
	for _, i := range roads {
		if s.roads[i].Priority > s.roads[main].Priority {
			main = i
		}
	}

	phases := make([]int, len(roads))
	both := false
	for i, road := range roads {
		// Doubling the angles makes opposite directions equal.
		difference := between(2*s.roads[main].endAngle, 2*s.roads[road].endAngle)
		if difference > math.Pi/2 && difference < 3*math.Pi/2 {
			phases[i] = 1
			both = true
		}
	}
	if !both {
		return
	}
	for i, road := range roads {
		s.roads[road].controlled = true
		s.roads[road].phase = phases[i]
	}
}

// light returns the light for vehicles at the end of a road.
func (s *Simulation) light(road int) Light {
	if !s.roads[road].controlled {
		return Green
	}
	start := uint64(s.roads[road].phase * phaseSteps)
	switch step := (s.tick + cycleSteps - start) % cycleSteps; {
	case step < greenSteps:
		return Green
	case step < greenSteps+yellowSteps:
		return Yellow
	}
	return Red
}

func (s *Simulation) allGreen(permits []permit) bool {
	for _, p := range permits {
		if s.light(p.from) != Green {
			return false
		}
	}
	return true
}

// revokePermits stops vehicles at lights that are no longer green.
// Vehicles too close to stop comfortably continue.
func (s *Simulation) revokePermits(v *vehicleState) {
	braking := v.Speed * v.Speed / (2 * v.Driver.ComfortDeceleration)
	for i, p := range v.permits {
		if v.travelled+braking < p.stop && s.light(p.from) != Green {
			// Permits granted together are only useful together.
			for i > 0 && v.permits[i-1].stop == p.stop {
				i--
			}
			v.permits = v.permits[:i]
			return
		}
	}
}

// Signals returns the current state of all traffic lights.
func (s *Simulation) Signals() []Signal {
	var signals []Signal
	for i, r := range s.roads {
		if r.controlled {
			signals = append(signals, Signal{RoadID: r.ID, Position: r.stopLine, Light: s.light(i)})
		}
	}
	return signals
}
