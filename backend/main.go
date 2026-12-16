package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/scenario"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/server"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/simulation"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "HTTP listen address")
	name := flag.String("scenario", "zagreb", "scenario to run: zagreb or ring")
	rate := flag.Float64("rate", 2000, "trips per hour in the zagreb scenario")
	vehicles := flag.Int("vehicles", 24, "number of vehicles in the ring scenario")
	seed := flag.Uint64("seed", 1, "random seed")
	flag.Parse()

	sim, err := load(*name, *rate, *vehicles, *seed)
	if err != nil {
		log.Fatal(err)
	}
	if err := run(*addr, sim); err != nil {
		log.Fatal(err)
	}
}

func load(name string, rate float64, vehicles int, seed uint64) (*simulation.Simulation, error) {
	switch name {
	case "ring":
		return scenario.Ring(vehicles, seed)
	case "zagreb":
		return scenario.Zagreb(rate, seed)
	default:
		return nil, fmt.Errorf("unknown scenario %q", name)
	}
}

func run(addr string, sim *simulation.Simulation) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Handler:           server.NewHandler(ctx, sim),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		srv.Close()
	}()

	log.Printf("listening on http://%s", addr)
	if err := srv.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
