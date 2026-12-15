package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/server"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/simulation"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "HTTP listen address")
	flag.Parse()

	if err := run(*addr); err != nil {
		log.Fatal(err)
	}
}

func run(addr string) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	sim, err := newSimulation()
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           server.NewHandler(ctx, sim),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		srv.Close()
	}()

	log.Printf("listening on http://%s", addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func newSimulation() (*simulation.Simulation, error) {
	return simulation.New(
		[]simulation.Road{{
			ID:    "road-1",
			Start: simulation.Point{X: 0, Y: 0},
			End:   simulation.Point{X: 300, Y: 0},
		}},
		[]simulation.Vehicle{{ID: 1, RoadID: "road-1", Speed: 13.9}},
	)
}
