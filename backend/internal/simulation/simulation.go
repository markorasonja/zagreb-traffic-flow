// Package simulation contains the traffic engine.
// All values use metres, seconds and metres per second.
package simulation

import (
	"fmt"
	"math"
	"slices"
)

// TimeStep is the simulated duration of one step in seconds.
const TimeStep = 0.1

type Point struct {
	X, Y float64
}

// Road is a straight one-way road.
type Road struct {
	ID         string
	Start, End Point
}

func (r Road) Length() float64 {
	return math.Hypot(r.End.X-r.Start.X, r.End.Y-r.Start.Y)
}

// Vehicle position is the distance from the start of its road.
type Vehicle struct {
	ID       int
	RoadID   string
	Position float64
	Speed    float64
}

type Simulation struct {
	tick     uint64
	roads    []Road
	lengths  map[string]float64
	initial  []Vehicle
	vehicles []Vehicle
}

func New(roads []Road, vehicles []Vehicle) (*Simulation, error) {
	lengths := make(map[string]float64, len(roads))
	for _, r := range roads {
		if _, exists := lengths[r.ID]; exists {
			return nil, fmt.Errorf("duplicate road %q", r.ID)
		}
		if r.Length() <= 0 {
			return nil, fmt.Errorf("road %q has no length", r.ID)
		}
		lengths[r.ID] = r.Length()
	}
	for _, v := range vehicles {
		if _, exists := lengths[v.RoadID]; !exists {
			return nil, fmt.Errorf("vehicle %d is on unknown road %q", v.ID, v.RoadID)
		}
	}
	return &Simulation{
		roads:    slices.Clone(roads),
		lengths:  lengths,
		initial:  slices.Clone(vehicles),
		vehicles: slices.Clone(vehicles),
	}, nil
}

// Step advances the simulation by TimeStep.
// Vehicles that reach the end of a road return to its start.
func (s *Simulation) Step() {
	s.tick++
	for i := range s.vehicles {
		v := &s.vehicles[i]
		v.Position = math.Mod(v.Position+v.Speed*TimeStep, s.lengths[v.RoadID])
	}
}

// Reset restores the initial state.
func (s *Simulation) Reset() {
	s.tick = 0
	s.vehicles = slices.Clone(s.initial)
}

// Time returns the simulated time in seconds.
func (s *Simulation) Time() float64 {
	return float64(s.tick) * TimeStep
}

// Roads returns a copy of the roads.
func (s *Simulation) Roads() []Road {
	return slices.Clone(s.roads)
}

// Vehicles returns a copy of the current vehicles.
func (s *Simulation) Vehicles() []Vehicle {
	return slices.Clone(s.vehicles)
}
