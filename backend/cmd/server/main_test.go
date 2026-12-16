package main

import (
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/JABIR-YASSER/devpulse/backend/internal/monitoring"
)

type httpResult struct {
	status int
	body   string
	err    error
}

func TestServeUntilSignalDrainsInflightRequest(t *testing.T) {
	requestStarted := make(chan struct{})
	releaseRequest := make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(releaseRequest) })

	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			close(requestStarted)
			<-releaseRequest
			_, _ = io.WriteString(w, "request completed")
		}),
		ReadHeaderTimeout: time.Second,
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	stop := make(chan os.Signal, 1)
	monitoringCanceled := make(chan struct{})
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- serveUntilSignal(server, listener, stop, func() { close(monitoringCanceled) })
	}()

	responseDone := make(chan httpResult, 1)
	go func() {
		response, requestErr := http.Get("http://" + listener.Addr().String())
		if requestErr != nil {
			responseDone <- httpResult{err: requestErr}
			return
		}
		defer response.Body.Close()
		body, readErr := io.ReadAll(response.Body)
		responseDone <- httpResult{status: response.StatusCode, body: string(body), err: readErr}
	}()

	select {
	case <-requestStarted:
	case <-time.After(time.Second):
		t.Fatal("request did not enter the handler")
	}
	stop <- os.Interrupt
	select {
	case <-monitoringCanceled:
	case <-time.After(time.Second):
		t.Fatal("monitoring was not cancelled when shutdown began")
	}

	select {
	case err := <-serveDone:
		t.Fatalf("production serve path stopped before the in-flight request drained: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	releaseOnce.Do(func() { close(releaseRequest) })
	select {
	case result := <-responseDone:
		if result.err != nil {
			t.Fatalf("in-flight request failed: %v", result.err)
		}
		if result.status != http.StatusOK || result.body != "request completed" {
			t.Fatalf("unexpected in-flight response: %+v", result)
		}
	case <-time.After(time.Second):
		t.Fatal("in-flight request did not complete")
	}

	select {
	case err := <-serveDone:
		if err != nil {
			t.Fatalf("production serve path returned an error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("production serve path did not return after graceful shutdown")
	}

	connection, err := net.DialTimeout("tcp", listener.Addr().String(), 100*time.Millisecond)
	if err == nil {
		connection.Close()
		t.Fatal("listener accepted a connection after shutdown")
	}
}

func TestParseCollectionInterval(t *testing.T) {
	if got, err := parseCollectionInterval(""); err != nil || got != monitoring.DefaultInterval {
		t.Fatalf("default interval = %s, err=%v; want %s", got, err, monitoring.DefaultInterval)
	}
	if got, err := parseCollectionInterval(" 250ms "); err != nil || got != 250*time.Millisecond {
		t.Fatalf("configured interval = %s, err=%v; want 250ms", got, err)
	}
	for _, value := range []string{"invalid", "0", "-1s"} {
		if _, err := parseCollectionInterval(value); err == nil {
			t.Errorf("parseCollectionInterval(%q) succeeded, want error", value)
		}
	}
}
