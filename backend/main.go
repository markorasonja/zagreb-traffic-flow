package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/server"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "HTTP listen address")
	hour := flag.Float64("hour", 7, "time of day at which the simulation starts")
	flag.Parse()
	if err := run(*addr, *hour); err != nil {
		log.Fatal(err)
	}
}

func run(addr string, hour float64) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	log.Print("loading the city")
	c, err := city.Zagreb()
	if err != nil {
		return err
	}
	handler, err := server.NewHandler(ctx, c, hour)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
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
