package server

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/scenario"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/simulation"
)

func newTestSimulation(t *testing.T) *simulation.Simulation {
	t.Helper()
	sim, err := scenario.Ring(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	return sim
}

func TestLoopCommands(t *testing.T) {
	l := newLoop(newTestSimulation(t))
	assertTime := func(want float64) {
		t.Helper()
		if got := l.sim.Time(); got != want {
			t.Errorf("time = %v, want %v", got, want)
		}
	}

	l.tick()
	assertTime(0)

	l.handle(commandStart)
	l.tick()
	assertTime(simulation.TimeStep)

	l.handle(commandPause)
	l.tick()
	assertTime(simulation.TimeStep)

	l.handle(commandStart)
	l.handle(commandReset)
	l.tick()
	assertTime(0)
}

func TestPublishKeepsLatestSnapshot(t *testing.T) {
	ch := make(chan snapshotMessage, 1)
	publish(ch, snapshotMessage{Time: 1})
	publish(ch, snapshotMessage{Time: 2})
	if got := (<-ch).Time; got != 2 {
		t.Errorf("time = %v, want 2", got)
	}
}

func TestWebSocketSession(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	server := httptest.NewServer(NewHandler(ctx, newTestSimulation(t)))
	defer server.Close()

	conn, _, err := websocket.Dial(ctx, server.URL+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	var network networkMessage
	if err := wsjson.Read(ctx, conn, &network); err != nil {
		t.Fatal(err)
	}
	if network.Type != "network" || len(network.Roads) != 1 {
		t.Fatalf("unexpected network message: %+v", network)
	}

	var snapshot snapshotMessage
	if err := wsjson.Read(ctx, conn, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Running || snapshot.Time != 0 || len(snapshot.Vehicles) != 1 {
		t.Fatalf("unexpected initial snapshot: %+v", snapshot)
	}

	if err := wsjson.Write(ctx, conn, commandMessage{Type: commandStart}); err != nil {
		t.Fatal(err)
	}
	for snapshot.Time == 0 {
		if err := wsjson.Read(ctx, conn, &snapshot); err != nil {
			t.Fatal(err)
		}
	}
	if !snapshot.Running || snapshot.Vehicles[0].Position <= 0 {
		t.Errorf("vehicle did not move: %+v", snapshot)
	}
}

func TestHistoryIsSentToNewClients(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sim := newTestSimulation(t)
	for range 250 {
		sim.Step()
	}
	server := httptest.NewServer(NewHandler(ctx, sim))
	defer server.Close()

	conn, _, err := websocket.Dial(ctx, server.URL+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	var network networkMessage
	if err := wsjson.Read(ctx, conn, &network); err != nil {
		t.Fatal(err)
	}
	var history historyMessage
	if err := wsjson.Read(ctx, conn, &history); err != nil {
		t.Fatal(err)
	}
	if history.Type != "history" || len(history.Samples) != 2 {
		t.Errorf("unexpected history: %+v", history)
	}
}
