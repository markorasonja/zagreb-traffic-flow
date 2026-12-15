package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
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
	name := flag.String("scenario", "ring", "scenario to run: ring or zagreb")
	vehicles := flag.Int("vehicles", 24, "number of vehicles in the ring scenario")
	seed := flag.Uint64("seed", 1, "random seed in the ring scenario")
	flag.Parse()

	sim, err := load(*name, *vehicles, *seed)
	if err != nil {
		log.Fatal(err)
	}
	if err := run(*addr, sim); err != nil {
		log.Fatal(err)
	}
}

func load(name string, vehicles int, seed uint64) (*simulation.Simulation, error) {
	switch name {
	case "ring":
		return scenario.Ring(vehicles, seed)
	case "zagreb":
		return scenario.Zagreb()
	default:
		return nil, fmt.Errorf("unknown scenario %q", name)
	}
}

func run(addr string, sim *simulation.Simulation) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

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
