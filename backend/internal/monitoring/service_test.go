package monitoring

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JABIR-YASSER/devpulse/backend/internal/metrics"
)

type fakeCPU struct {
	err   error
	calls atomic.Int32
}

func (f *fakeCPU) Collect(context.Context) (metrics.CPU, error) {
	f.calls.Add(1)
	return metrics.CPU{}, f.err
}

type fakeMemory struct{ err error }

func (f fakeMemory) Collect(context.Context) (metrics.Memory, error) { return metrics.Memory{}, f.err }

type fakeDisk struct{ err error }

func (f fakeDisk) Collect(context.Context) (metrics.Disk, error) { return metrics.Disk{}, f.err }

type fakeNetwork struct{ err error }

func (f fakeNetwork) Collect(context.Context) (metrics.Network, error) {
	return metrics.Network{}, f.err
}

type fakeSystem struct{ err error }

func (f fakeSystem) Collect(context.Context) (metrics.System, error) { return metrics.System{}, f.err }

func dependencies(cpu *fakeCPU, memoryErr error) Dependencies {
	return Dependencies{
		CPU: cpu, Memory: fakeMemory{err: memoryErr}, Disk: fakeDisk{}, Network: fakeNetwork{}, System: fakeSystem{},
	}
}

func newTestService(t *testing.T, interval time.Duration, deps Dependencies) *Service {
	t.Helper()
	service, err := New(interval, deps, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func TestNewValidatesIntervalAndDependencies(t *testing.T) {
	cpu := &fakeCPU{}
	for _, interval := range []time.Duration{0, -time.Second} {
		if _, err := New(interval, dependencies(cpu, nil), nil); err == nil {
			t.Fatalf("expected invalid interval %s to fail", interval)
		}
	}
	if _, err := New(time.Second, Dependencies{}, nil); err == nil {
		t.Fatal("expected missing collectors to fail")
	}
	if DefaultInterval != time.Second {
		t.Fatalf("default interval = %s, want 1s", DefaultInterval)
	}
}

func TestCollectOncePreservesPartialResultsWhenCollectorFails(t *testing.T) {
	cpu := &fakeCPU{}
	service := newTestService(t, time.Second, dependencies(cpu, errors.New("memory unavailable")))
	snapshot := service.CollectOnce(context.Background())

	if snapshot.CPU == nil || snapshot.Disk == nil || snapshot.Network == nil || snapshot.System == nil {
		t.Fatalf("successful collectors should remain in partial result: %+v", snapshot)
	}
	if snapshot.Memory != nil || len(snapshot.Errors) != 1 || snapshot.Errors[0].Collector != "memory" {
		t.Fatalf("expected only memory failure: %+v", snapshot)
	}
}

func TestRunCollectsImmediatelyAndStopsOnCancellation(t *testing.T) {
	cpu := &fakeCPU{}
	service := newTestService(t, 20*time.Millisecond, dependencies(cpu, nil))
	output := make(chan metrics.Snapshot, 4)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- service.Run(ctx, output) }()

	select {
	case <-output:
	case <-time.After(time.Second):
		cancel()
		t.Fatal("monitoring service did not collect immediately")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned error after cancellation: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("monitoring service did not stop after cancellation")
	}
}

func TestRunRejectsNilContextAndOutput(t *testing.T) {
	cpu := &fakeCPU{}
	service := newTestService(t, time.Second, dependencies(cpu, nil))
	if err := service.Run(nil, make(chan metrics.Snapshot, 1)); err == nil {
		t.Fatal("expected nil context to fail")
	}
	if err := service.Run(context.Background(), nil); err == nil {
		t.Fatal("expected nil output channel to fail")
	}
}
