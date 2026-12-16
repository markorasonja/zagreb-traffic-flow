package server

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/simulation"
)

const writeTimeout = 5 * time.Second

type handler struct {
	ctx     context.Context
	loop    *loop
	network networkMessage
}

// NewHandler starts the simulation loop and serves it at /ws until ctx is done.
func NewHandler(ctx context.Context, sim *simulation.Simulation) http.Handler {
	h := &handler{ctx: ctx, loop: newLoop(sim), network: newNetworkMessage(sim)}
	go h.loop.run(ctx)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws", h.serveWebSocket)
	return mux
}

func (h *handler) serveWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		log.Printf("accept websocket: %v", err)
		return
	}
	defer conn.CloseNow()

	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()

	go func() {
		defer cancel()
		h.readCommands(ctx, conn)
	}()
	h.writeUpdates(ctx, conn)
}

func (h *handler) readCommands(ctx context.Context, conn *websocket.Conn) {
	for {
		var message commandMessage
		if err := wsjson.Read(ctx, conn, &message); err != nil {
			return
		}
		select {
		case h.loop.commands <- message.Type:
		case <-ctx.Done():
			return
		}
	}
}

func (h *handler) writeUpdates(ctx context.Context, conn *websocket.Conn) {
	if err := write(ctx, conn, h.network); err != nil {
		return
	}

	snapshots := make(chan snapshotMessage, 1)
	select {
	case h.loop.subscribe <- snapshots:
	case <-ctx.Done():
		return
	}
	defer func() {
		select {
		case h.loop.unsubscribe <- snapshots:
		case <-h.ctx.Done():
		}
	}()

	var lastSample float64
	for {
		select {
		case snapshot := <-snapshots:
			// The history is sent only when it has changed.
			if last := lastSampleTime(snapshot.samples); last != lastSample {
				if err := write(ctx, conn, newHistoryMessage(snapshot.samples)); err != nil {
					return
				}
				lastSample = last
			}
			if err := write(ctx, conn, snapshot); err != nil {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func lastSampleTime(samples []simulation.Sample) float64 {
	if len(samples) == 0 {
		return 0
	}
	return samples[len(samples)-1].Time
}

func write(ctx context.Context, conn *websocket.Conn, message any) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return wsjson.Write(ctx, conn, message)
}
