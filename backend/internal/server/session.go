// Package server runs the simulation and shows it to clients over WebSocket.
package server

import (
	"context"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/traffic"
)

const (
	frameInterval = 50 * time.Millisecond
	// The simulation uses at most this part of every frame.
	stepBudget    = 42 * time.Millisecond
	stateInterval = 400 * time.Millisecond
	flowInterval  = time.Second
	// Traffic builds up for this long before the requested time.
	warmUp  = 75 * 60.0
	maxRate = 240.0
)

// session owns the simulation. Only the run goroutine uses it.
type session struct {
	city   *city.City
	engine *traffic.Engine
	// twin continues without the changes made by the user.
	twin      *traffic.Engine
	twinStart float64
	settings  traffic.Settings
	seed      uint64

	running bool
	rate    float64
	// readyAt is the time until which the simulation runs as fast as possible.
	readyAt   float64
	startedAt float64
	due       float64
	measured  float64
	lastStep  time.Time
	closed    []int
	// planning is set while new routes are prepared, and outdated when closures changed since then.
	planning, outdated bool
	plans              chan plan

	lastState, lastFlow time.Time
	generation          int

	clients  map[*client]struct{}
	commands chan clientCommand
	join     chan *client
	leave    chan *client
}

type plan struct {
	closures   *traffic.Closures
	generation int
}

type clientCommand struct {
	client  *client
	command command
}

func newSession(c *city.City, hour float64) *session {
	s := &session{
		city: c, settings: traffic.DefaultSettings(), seed: 1, running: true, rate: 15,
		clients: make(map[*client]struct{}), commands: make(chan clientCommand),
		join: make(chan *client), leave: make(chan *client),
		plans:    make(chan plan, 1),
		lastStep: time.Now(),
	}
	s.engine = traffic.New(c, c.Times, s.settings, 0, s.seed)
	s.restart(hour)
	return s
}

func (s *session) restart(hour float64) {
	s.readyAt = math.Max(0, math.Min(24, hour)) * 3600
	s.startedAt = math.Max(0, s.readyAt-warmUp)
	s.engine.Restart(s.settings, s.startedAt, s.seed)
	s.twin, s.closed = nil, nil
	s.due = 0
	s.generation++
}

func (s *session) run(ctx context.Context) {
	ticker := time.NewTicker(frameInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.advance(now)
			s.publish(now)
		case p := <-s.plans:
			s.apply(p)
		case c := <-s.commands:
			s.handle(c)
		case c := <-s.join:
			s.clients[c] = struct{}{}
			c.generation = -1
		case c := <-s.leave:
			delete(s.clients, c)
		}
	}
}

func (s *session) warmingUp() bool { return s.engine.Time() < s.readyAt }

// advance moves the simulation by the time that has passed since the last frame.
func (s *session) advance(now time.Time) {
	passed := math.Min(now.Sub(s.lastStep).Seconds(), 0.25)
	s.lastStep = now
	if !s.running && !s.warmingUp() || len(s.clients) == 0 {
		s.due, s.measured = 0, 0
		return
	}
	if s.warmingUp() {
		s.due = math.Inf(1)
	} else {
		if math.IsInf(s.due, 1) {
			s.due = 0
		}
		s.due += passed * s.rate
	}
	steps := 0
	for start := time.Now(); s.due >= traffic.TimeStep && time.Since(start) < stepBudget; steps++ {
		s.step()
		s.due -= traffic.TimeStep
		if s.warmingUp() != math.IsInf(s.due, 1) {
			s.due = 0
		}
	}
	if passed > 0 {
		s.measured += (float64(steps)*traffic.TimeStep/passed - s.measured) * 0.1
	}
	// Time that cannot be caught up is dropped.
	if !math.IsInf(s.due, 1) {
		s.due = math.Min(s.due, 1+s.rate*0.1)
	}
}

func (s *session) step() {
	if s.twin == nil {
		s.engine.Step()
		return
	}
	var group sync.WaitGroup
	group.Add(1)
	go func() {
		defer group.Done()
		s.twin.Step()
	}()
	s.engine.Step()
	group.Wait()
}

// compare keeps a copy of the simulation before the first change.
func (s *session) compare() {
	if s.twin == nil {
		s.twin = s.engine.Clone()
		s.twinStart = s.engine.Time()
	}
}

func (s *session) handle(c clientCommand) {
	switch m := c.command; m.Type {
	case "view":
		c.client.view = m.View
		c.client.moved = true
	case "run":
		s.running = m.Running
	case "rate":
		if m.Rate >= 0.5 && m.Rate <= maxRate {
			s.rate = m.Rate
		}
	case "settings":
		if m.Settings == nil {
			return
		}
		s.settings = m.Settings.Limited()
		s.engine.SetSettings(s.settings)
		if s.twin != nil {
			s.twin.SetSettings(s.settings)
		}
	case "bridge":
		s.setBridge(m.Bridge, m.Closed)
	case "incident":
		if edge := s.nearestEdge(m.X, m.Y); edge >= 0 {
			twin := s.twin
			s.compare()
			if !s.engine.AddIncident(edge, m.Crash) {
				s.twin = twin
			}
		}
	case "endComparison":
		for _, bridge := range slices.Clone(s.closed) {
			s.setBridge(bridge, false)
		}
		s.twin = nil
	case "restart":
		if m.Seed > 0 {
			s.seed = m.Seed
		}
		s.restart(m.Hour)
	}
	s.lastState, s.lastFlow = time.Time{}, time.Time{}
}

func (s *session) setBridge(bridge int, closed bool) {
	if bridge < 0 || bridge >= len(s.city.Bridges) || slices.Contains(s.closed, bridge) == closed {
		return
	}
	s.compare()
	if closed {
		s.closed = append(s.closed, bridge)
	} else {
		s.closed = slices.DeleteFunc(slices.Clone(s.closed), func(b int) bool { return b == bridge })
	}
	s.planClosures()
}

// planClosures finds new routes in the background, so the simulation does not stop meanwhile.
func (s *session) planClosures() {
	if s.planning {
		s.outdated = true
		return
	}
	s.planning, s.outdated = true, false
	var edges []int32
	for _, bridge := range s.closed {
		edges = append(edges, s.city.Bridges[bridge].Edges...)
	}
	find, generation := s.engine.PlanClosures(edges), s.generation
	go func() { s.plans <- plan{find(), generation} }()
}

func (s *session) apply(p plan) {
	s.planning = false
	if p.generation == s.generation {
		s.engine.Apply(p.closures)
		s.lastFlow = time.Time{}
	}
	if s.outdated {
		s.planClosures()
	}
}

func (s *session) nearestEdge(x, y float32) int32 {
	best, closest := int32(-1), float32(40*40)
	for i := range s.city.Edges {
		for _, p := range s.city.Edges[i].Points {
			if math.Abs(float64(p.X-x)) > 600 || math.Abs(float64(p.Y-y)) > 600 {
				continue
			}
			if d := distanceToEdge(s.city.Edges[i].Points, x, y); d < closest {
				best, closest = int32(i), d
			}
			break
		}
	}
	return best
}

// distanceToEdge returns the squared distance to a line.
func distanceToEdge(points []city.Point, x, y float32) float32 {
	best := float32(math.MaxFloat32)
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		dx, dy := b.X-a.X, b.Y-a.Y
		t := float32(0)
		if l := dx*dx + dy*dy; l > 0 {
			t = max(0, min(1, ((x-a.X)*dx+(y-a.Y)*dy)/l))
		}
		ex, ey := a.X+dx*t-x, a.Y+dy*t-y
		best = min(best, ex*ex+ey*ey)
	}
	return best
}

func (s *session) publish(now time.Time) {
	if len(s.clients) == 0 {
		return
	}
	state := now.Sub(s.lastState) >= stateInterval
	flow := now.Sub(s.lastFlow) >= flowInterval
	var flowMessage []byte
	if flow {
		s.lastFlow = now
		flowMessage = encodeFlow(s.engine, s.twin, len(s.city.Edges))
	}
	if state {
		s.lastState = now
	}
	for c := range s.clients {
		if state || c.generation != s.generation {
			c.send(s.stateFor(c))
		}
		if flow {
			c.send(message{data: flowMessage, binary: true})
		}
		if simulated := s.engine.Time(); simulated != c.frameTime || c.moved {
			// Large views are sent less often.
			if !c.moved && now.Sub(c.lastFrame) < c.pause {
				continue
			}
			frame := encodeFrame(s.engine, c.view)
			c.frameTime, c.lastFrame, c.moved = simulated, now, false
			c.pause = 0
			if len(frame) > 60_000 {
				c.pause = 90 * time.Millisecond
			}
			c.send(message{data: frame, binary: true})
		}
	}
}
