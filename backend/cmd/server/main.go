package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/JABIR-YASSER/devpulse/backend/internal/api"
	"github.com/JABIR-YASSER/devpulse/backend/internal/metrics"
	"github.com/JABIR-YASSER/devpulse/backend/internal/monitoring"
)

const defaultAddress = "127.0.0.1:8080"
const shutdownTimeout = 5 * time.Second
const collectionIntervalEnvironment = "DEVPULSE_COLLECTION_INTERVAL"

func main() {
	if err := run(); err != nil {
		log.Fatalf("DevPulse server stopped: %v", err)
	}
}

func run() error {
	address := os.Getenv("DEVPULSE_ADDR")
	if address == "" {
		address = defaultAddress
	}
	interval, err := parseCollectionInterval(os.Getenv(collectionIntervalEnvironment))
	if err != nil {
		return err
	}
	service, err := monitoring.NewDefaultWithInterval(interval)
	if err != nil {
		return fmt.Errorf("configure monitoring service: %w", err)
	}

	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", address, err)
	}

	latest := monitoring.NewSnapshotStore()
	monitorContext, cancelMonitoring := context.WithCancel(context.Background())
	snapshots := make(chan metrics.Snapshot, 1)
	monitorDone := make(chan error, 1)
	go func() {
		monitorDone <- service.Run(monitorContext, snapshots)
	}()
	snapshotForwarderDone := make(chan struct{})
	go func() {
		defer close(snapshotForwarderDone)
		for {
			select {
			case snapshot := <-snapshots:
				latest.Store(snapshot)
			case <-monitorContext.Done():
				return
			}
		}
	}()

	server := &http.Server{
		Handler:           api.NewRouter(latest),
		ReadHeaderTimeout: 5 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	defer signal.Stop(stop)

	log.Printf("DevPulse API listening on http://%s (collection interval %s)", listener.Addr(), interval)
	serveErr := serveUntilSignal(server, listener, stop, cancelMonitoring)
	cancelMonitoring()
	monitorErr := waitForMonitoring(monitorDone)
	forwarderErr := waitForSnapshotForwarder(snapshotForwarderDone)
	return errors.Join(serveErr, monitorErr, forwarderErr)
}

func parseCollectionInterval(value string) (time.Duration, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return monitoring.DefaultInterval, nil
	}
	interval, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", collectionIntervalEnvironment, err)
	}
	if interval <= 0 {
		return 0, fmt.Errorf("%s must be greater than zero", collectionIntervalEnvironment)
	}
	return interval, nil
}

func waitForMonitoring(done <-chan error) error {
	timer := time.NewTimer(shutdownTimeout)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("stop monitoring service: %w", err)
		}
		return nil
	case <-timer.C:
		return errors.New("monitoring service did not stop before shutdown timeout")
	}
}

func waitForSnapshotForwarder(done <-chan struct{}) error {
	timer := time.NewTimer(shutdownTimeout)
	defer timer.Stop()
	select {
	case <-done:
		return nil
	case <-timer.C:
		return errors.New("snapshot forwarder did not stop before shutdown timeout")
	}
}

// serveUntilSignal is the production serve-and-shutdown path. It accepts a
// listener so lifecycle behavior can be tested with an ephemeral loopback port.
func serveUntilSignal(server *http.Server, listener net.Listener, stop <-chan os.Signal, beforeShutdown func()) error {
	if server == nil || listener == nil || stop == nil {
		return errors.New("server, listener, and stop channel are required")
	}

	serveErrors := make(chan error, 1)
	go func() {
		serveErrors <- server.Serve(listener)
	}()

	select {
	case err := <-serveErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-stop:
		if beforeShutdown != nil {
			beforeShutdown()
		}
		shutdownErr := shutdownHTTPServer(server)
		serveErr := <-serveErrors
		if errors.Is(serveErr, http.ErrServerClosed) {
			serveErr = nil
		}
		return errors.Join(shutdownErr, serveErr)
	}
}

func shutdownHTTPServer(server *http.Server) error {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
		if closeErr := server.Close(); closeErr != nil {
			log.Printf("forced shutdown failed: %v", closeErr)
			return errors.Join(err, closeErr)
		}
		return err
	}
	return nil
}
