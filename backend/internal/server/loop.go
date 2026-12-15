// Package server runs a simulation and shares it with clients over WebSocket.
package server

import (
	"context"
	"time"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/simulation"
)

type command string

const (
	commandStart command = "start"
	commandPause command = "pause"
	commandReset command = "reset"
	commandBrake command = "brake"
)

const brakingVehicleID = 1

const tickInterval = time.Duration(simulation.TimeStep * float64(time.Second))

// loop owns the simulation. Only the run goroutine accesses its state.
type loop struct {
	sim         *simulation.Simulation
	running     bool
	subscribers map[chan snapshotMessage]struct{}

	commands    chan command
	subscribe   chan chan snapshotMessage
	unsubscribe chan chan snapshotMessage
}

func newLoop(sim *simulation.Simulation) *loop {
	return &loop{
		sim:         sim,
		subscribers: make(map[chan snapshotMessage]struct{}),
		commands:    make(chan command),
		subscribe:   make(chan chan snapshotMessage),
		unsubscribe: make(chan chan snapshotMessage),
	}
}

func (l *loop) run(ctx context.Context) {
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.tick()
		case c := <-l.commands:
			l.handle(c)
		case ch := <-l.subscribe:
			l.subscribers[ch] = struct{}{}
			publish(ch, newSnapshotMessage(l.sim, l.running))
		case ch := <-l.unsubscribe:
			delete(l.subscribers, ch)
		}
	}
}

func (l *loop) tick() {
	if !l.running {
		return
	}
	l.sim.Step()
	l.broadcast()
}

func (l *loop) handle(c command) {
	switch c {
	case commandStart:
		l.running = true
	case commandPause:
		l.running = false
	case commandReset:
		l.running = false
		l.sim.Reset()
	case commandBrake:
		l.sim.Brake(brakingVehicleID)
	default:
		return
	}
	l.broadcast()
}

func (l *loop) broadcast() {
	message := newSnapshotMessage(l.sim, l.running)
	for ch := range l.subscribers {
		publish(ch, message)
	}
}

// publish replaces an unread snapshot so slow clients never block the loop.
// The channel must have a buffer of one.
func publish(ch chan snapshotMessage, message snapshotMessage) {
	select {
	case <-ch:
	default:
	}
	ch <- message
}
