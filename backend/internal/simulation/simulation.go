// Package simulation contains the traffic engine.
// All values use metres, seconds and metres per second.
package simulation

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/network"
)

// TimeStep is the simulated duration of one step in seconds.
const TimeStep = 0.1

const (
	brakeDeceleration = 3.0
	brakeSteps        = 40
)

// Vehicle position is the distance of its front bumper from the start of its road.
type Vehicle struct {
	ID       int
	RoadID   string
	Position float64
	Speed    float64
	Length   float64
	Driver   Driver

	brakeStepsLeft int
}

// lane lists vehicle indexes in driving order.
// Each vehicle follows the next one and the last follows the first.
type lane struct {
	length   float64
	vehicles []int
}

type Simulation struct {
	tick          uint64
	roads         []network.Road
	lanes         []lane
	initial       []Vehicle
	vehicles      []Vehicle
	accelerations []float64
}

func New(roads []network.Road, vehicles []Vehicle) (*Simulation, error) {
	s := &Simulation{
		roads:         slices.Clone(roads),
		initial:       slices.Clone(vehicles),
		vehicles:      slices.Clone(vehicles),
		accelerations: make([]float64, len(vehicles)),
	}

	laneByRoad := make(map[string]int, len(roads))
	for i, r := range roads {
		if _, exists := laneByRoad[r.ID]; exists {
			return nil, fmt.Errorf("duplicate road %q", r.ID)
		}
		if r.Length() <= 0 {
			return nil, fmt.Errorf("road %q has no length", r.ID)
		}
		laneByRoad[r.ID] = i
		s.lanes = append(s.lanes, lane{length: r.Length()})
	}

	ids := make(map[int]struct{}, len(vehicles))
	for i, v := range vehicles {
		if _, exists := ids[v.ID]; exists {
			return nil, fmt.Errorf("duplicate vehicle %d", v.ID)
		}
		ids[v.ID] = struct{}{}

		laneIndex, exists := laneByRoad[v.RoadID]
		if !exists {
			return nil, fmt.Errorf("vehicle %d is on unknown road %q", v.ID, v.RoadID)
		}
		if r := roads[laneIndex]; r.From != r.To {
			return nil, fmt.Errorf("vehicle %d is on road %q, which is not a loop", v.ID, r.ID)
		}
		l := &s.lanes[laneIndex]
		if v.Position < 0 || v.Position >= l.length {
			return nil, fmt.Errorf("vehicle %d is outside road %q", v.ID, v.RoadID)
		}
		if v.Speed < 0 || v.Length <= 0 || !v.Driver.valid() {
			return nil, fmt.Errorf("vehicle %d has invalid parameters", v.ID)
		}
		l.vehicles = append(l.vehicles, i)
	}

	for _, l := range s.lanes {
		slices.SortFunc(l.vehicles, func(a, b int) int {
			return cmp.Compare(vehicles[a].Position, vehicles[b].Position)
		})
		for i := range l.vehicles {
			if len(l.vehicles) > 1 && s.gap(l, i) <= 0 {
				return nil, fmt.Errorf("vehicle %d overlaps the vehicle ahead", vehicles[l.vehicles[i]].ID)
			}
		}
	}
	return s, nil
}

// Step advances the simulation by TimeStep.
// All accelerations are computed before any vehicle moves.
func (s *Simulation) Step() {
	s.tick++
	for _, l := range s.lanes {
		for i, index := range l.vehicles {
			s.accelerations[index] = s.acceleration(l, i)
		}
	}
	for _, l := range s.lanes {
		for _, index := range l.vehicles {
			v := &s.vehicles[index]
			v.Speed = math.Max(0, v.Speed+s.accelerations[index]*TimeStep)
			v.Position = math.Mod(v.Position+v.Speed*TimeStep, l.length)
			v.brakeStepsLeft = max(0, v.brakeStepsLeft-1)
		}
	}
}

func (s *Simulation) acceleration(l lane, i int) float64 {
	v := s.vehicles[l.vehicles[i]]
	var acceleration float64
	if len(l.vehicles) == 1 {
		acceleration = v.Driver.freeAcceleration(v.Speed)
	} else {
		leader := s.vehicles[l.leader(i)]
		acceleration = v.Driver.followingAcceleration(v.Speed, s.gap(l, i), leader.Speed)
	}
	if v.brakeStepsLeft > 0 {
		acceleration = math.Min(acceleration, -brakeDeceleration)
	}
	return acceleration
}

func (l lane) leader(i int) int {
	return l.vehicles[(i+1)%len(l.vehicles)]
}

// gap returns the distance to the rear bumper of the vehicle ahead.
func (s *Simulation) gap(l lane, i int) float64 {
	v, leader := s.vehicles[l.vehicles[i]], s.vehicles[l.leader(i)]
	distance := leader.Position - v.Position
	if distance < 0 {
		distance += l.length
	}
	return distance - leader.Length
}

// Brake makes a vehicle brake for a few seconds. Unknown vehicles are ignored.
func (s *Simulation) Brake(vehicleID int) {
	for i := range s.vehicles {
		if s.vehicles[i].ID == vehicleID {
			s.vehicles[i].brakeStepsLeft = brakeSteps
		}
	}
}

// Reset restores the initial state.
func (s *Simulation) Reset() {
	s.tick = 0
	copy(s.vehicles, s.initial)
}

// Time returns the simulated time in seconds.
func (s *Simulation) Time() float64 {
	return float64(s.tick) * TimeStep
}

// Roads returns a copy of the roads.
func (s *Simulation) Roads() []network.Road {
	return slices.Clone(s.roads)
}

// Vehicles returns a copy of the current vehicles.
func (s *Simulation) Vehicles() []Vehicle {
	return slices.Clone(s.vehicles)
}
