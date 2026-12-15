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

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/scenario"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/server"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "HTTP listen address")
	vehicles := flag.Int("vehicles", 24, "number of vehicles")
	seed := flag.Uint64("seed", 1, "random seed")
	flag.Parse()

	if err := run(*addr, *vehicles, *seed); err != nil {
		log.Fatal(err)
	}
}

func run(addr string, vehicles int, seed uint64) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	sim, err := scenario.Ring(vehicles, seed)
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
