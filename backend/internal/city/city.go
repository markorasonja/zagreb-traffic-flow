// Package city holds the prepared model of Zagreb: its roads, trips and public transport.
// Coordinates and lengths are in metres, speeds in metres per second, times in seconds.
package city

import (
	"compress/gzip"
	"encoding/gob"
	"fmt"
	"io"
)

type Point struct {
	X, Y float32
}

// Class ranks roads by importance.
type Class uint8

const (
	LivingStreet Class = iota
	Residential
	Unclassified
	Tertiary
	Secondary
	Primary
	Trunk
	Motorway
)

// Edge is a one-way stretch of road between two junctions.
type Edge struct {
	Name     string
	Class    Class
	From, To int32
	Length   float32
	Speed    float32
	Lanes    uint8
	// Offset moves the first lane to the right of the road line.
	Offset    float32
	Points    []Point
	Crossings []Crossing
	// Phase is the traffic light phase in which vehicles may leave.
	Phase   uint8
	Bridge  int8
	Reverse int32
	// Moves are the possible ways to continue, as a range of City.Moves.
	FirstMove, MoveCount int32
}

// Crossing is a pedestrian crossing without traffic lights.
type Crossing struct {
	Position float32
	// Activity is the relative number of pedestrians.
	Activity float32
}

// Move leads through a junction from one edge to another.
type Move struct {
	From, To int32
	Length   float32
	Speed    float32
	Points   []Point
	// Lanes has a bit set for every lane this move can start from.
	Lanes uint8
	// Angle is positive for left turns.
	Angle float32
	// Yields lists moves that go first.
	Yields []int32
}

type Junction struct {
	Center Point
	Signal bool
	// Pedestrians is the relative number of people crossing here.
	Pedestrians float32
}

// Zone is a local committee area or a city entrance.
type Zone struct {
	Name     string
	District string
	Center   Point
	People   float32
	// Attraction is the relative number of trips that end here for work and other activities.
	Attraction float32
}

// Place is an edge where trips start, with a weight within its zone.
type Place struct {
	Edge int32
	Zone int32
	// Homes and Activities weigh the start of trips from home and from elsewhere.
	Homes, Activities float32
}

// Destination is an edge where trips end. Nearby destinations share one.
type Destination struct {
	Edge              int32
	Position          float32
	Zone              int32
	Homes, Activities float32
}

// Entrance is a road that leaves the modelled area.
type Entrance struct {
	Name    string
	In, Out int32
	// Daily is the number of vehicles in both directions on an average day.
	Daily float32
	// Counted is set when Daily comes from a traffic count.
	Counted bool
	Class   Class
}

type Bridge struct {
	Name   string
	Center Point
	Edges  []int32
}

// Line is a tram or bus line.
type Line struct {
	Name string
	Tram bool
}

// Pattern is one path of a line with its stops.
type Pattern struct {
	Line   int32
	Points []Point
	// Distances of Points and Stops from the start of the path.
	Distances []float32
	Stops     []float32
	StopNames []string
	// Spans tells which road edges the path follows.
	Spans []Span
}

// Span is a part of a path along a road edge.
type Span struct {
	Start, End         float32
	Edge               int32
	EdgeStart, EdgeEnd float32
	// Shared is set when the vehicle uses the same lane as cars.
	Shared bool
}

// Run is one scheduled journey.
type Run struct {
	Pattern int32
	// Departures in seconds after midnight, one per stop.
	Departures []int32
}

type City struct {
	Edges        []Edge
	Moves        []Move
	Junctions    []Junction
	Zones        []Zone
	Places       []Place
	Destinations []Destination
	Entrances    []Entrance
	Bridges      []Bridge
	Lines        []Line
	Patterns     []Pattern
	Runs         []Run
	// Times are usual rush hour travel times of edges in seconds.
	Times []float32
}

func (c *City) Write(w io.Writer) error {
	z, err := gzip.NewWriterLevel(w, gzip.BestCompression)
	if err != nil {
		return err
	}
	if err := gob.NewEncoder(z).Encode(c); err != nil {
		return fmt.Errorf("encode city: %w", err)
	}
	return z.Close()
}

func Read(r io.Reader) (*City, error) {
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, fmt.Errorf("open city: %w", err)
	}
	var c City
	if err := gob.NewDecoder(z).Decode(&c); err != nil {
		return nil, fmt.Errorf("decode city: %w", err)
	}
	return &c, nil
}
