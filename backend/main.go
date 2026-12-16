package main

import (
	"cmp"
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
	vehicles := flag.Int("vehicles", 0, "number of vehicles (default 200 in zagreb, 24 in ring)")
	seed := flag.Uint64("seed", 1, "random seed")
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
		return scenario.Ring(cmp.Or(vehicles, 24), seed)
	case "zagreb":
		return scenario.Zagreb(cmp.Or(vehicles, 200), seed)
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
