package collector

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/host"
)

type fakeSystemProvider struct {
	info    *host.InfoStat
	infoErr error
	cpus    int
	cpuErr  error
}

func (p fakeSystemProvider) InfoWithContext(context.Context) (*host.InfoStat, error) {
	return p.info, p.infoErr
}

func (p fakeSystemProvider) LogicalCPUCountWithContext(context.Context) (int, error) {
	return p.cpus, p.cpuErr
}

func TestSystemCollectsSupportedHostInformation(t *testing.T) {
	provider := fakeSystemProvider{
		info: &host.InfoStat{
			OS: "windows", PlatformVersion: "11", Hostname: "dev-machine",
			KernelVersion: "10.0", Uptime: 1234,
		},
		cpus: 16,
	}
	collector, err := newSystem(provider)
	if err != nil {
		t.Fatal(err)
	}
	fixedTime := time.Date(2026, 12, 10, 12, 0, 0, 0, time.FixedZone("local", 2*60*60))
	collector.now = func() time.Time { return fixedTime }

	got, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.OperatingSystem.Value == nil || *got.OperatingSystem.Value != "windows" {
		t.Fatalf("unexpected operating system: %+v", got.OperatingSystem)
	}
	if got.OSVersion.Value == nil || *got.OSVersion.Value != "11" {
		t.Fatalf("unexpected operating system version: %+v", got.OSVersion)
	}
	if got.Hostname.Value == nil || *got.Hostname.Value != "dev-machine" {
		t.Fatalf("unexpected hostname: %+v", got.Hostname)
	}
	if got.UptimeSeconds.Value == nil || *got.UptimeSeconds.Value != 1234 {
		t.Fatalf("unexpected uptime: %+v", got.UptimeSeconds)
	}
	if got.LogicalCores.Value == nil || *got.LogicalCores.Value != 16 {
		t.Fatalf("unexpected CPU count: %+v", got.LogicalCores)
	}
	if !got.Timestamp.Equal(fixedTime.UTC()) {
		t.Fatalf("timestamp = %s, want %s", got.Timestamp, fixedTime.UTC())
	}
}

func TestSystemMarksMissingProviderDataUnavailable(t *testing.T) {
	collector, err := newSystem(fakeSystemProvider{infoErr: errors.New("host info unavailable")})
	if err != nil {
		t.Fatal(err)
	}
	got, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !got.OperatingSystem.Available || !got.Architecture.Available {
		t.Fatal("runtime OS and architecture should remain available")
	}
	if got.OSVersion.Available || got.Hostname.Available || got.UptimeSeconds.Available || got.LogicalCores.Available {
		t.Fatalf("missing host values must be explicit: %+v", got)
	}
	if len(got.Warnings) != 2 {
		t.Fatalf("expected independent host and CPU warnings, got %+v", got.Warnings)
	}
}

func TestSystemPropagatesCancellation(t *testing.T) {
	collector, err := newSystem(fakeSystemProvider{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := collector.Collect(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
}
