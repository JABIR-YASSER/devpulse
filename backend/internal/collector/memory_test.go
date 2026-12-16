package collector

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/mem"
)

type fakeMemoryProvider struct {
	sample *mem.VirtualMemoryStat
	err    error
}

func (p fakeMemoryProvider) VirtualMemoryWithContext(context.Context) (*mem.VirtualMemoryStat, error) {
	return p.sample, p.err
}

func TestMemoryCalculatesUsageAndPreservesByteUnits(t *testing.T) {
	collector, err := newMemory(fakeMemoryProvider{sample: &mem.VirtualMemoryStat{
		Total:     1000,
		Used:      375,
		Available: 500,
		Free:      125,
	}})
	if err != nil {
		t.Fatal(err)
	}
	fixedTime := time.Date(2026, 12, 10, 12, 0, 0, 0, time.FixedZone("test", -3*60*60))
	collector.now = func() time.Time { return fixedTime }

	got, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalBytes != 1000 || got.UsedBytes != 375 || got.AvailableBytes != 500 {
		t.Fatalf("unexpected byte values: %+v", got)
	}
	if got.UsagePercent.Value == nil || *got.UsagePercent.Value != 37.5 {
		t.Fatalf("unexpected usage percent: %+v", got.UsagePercent)
	}
	if !got.Timestamp.Equal(fixedTime.UTC()) {
		t.Fatalf("timestamp = %s, want %s", got.Timestamp, fixedTime.UTC())
	}
}

func TestMemoryPreservesWindowsFreeAndAvailableSemantics(t *testing.T) {
	collector, err := newMemory(fakeMemoryProvider{sample: &mem.VirtualMemoryStat{
		Total: 1000, Used: 500, Available: 500, Free: 500,
	}})
	if err != nil {
		t.Fatal(err)
	}

	got, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.AvailableBytes != 500 || got.FreeBytes.Value == nil || *got.FreeBytes.Value != 500 {
		t.Fatalf("free and available values should preserve the provider's Windows semantics: %+v", got)
	}
}

func TestMemoryRejectsZeroTotalAndInvalidOrInconsistentValues(t *testing.T) {
	cases := []struct {
		name   string
		sample *mem.VirtualMemoryStat
	}{
		{name: "zero total", sample: &mem.VirtualMemoryStat{Total: 0}},
		{name: "used exceeds total", sample: &mem.VirtualMemoryStat{Total: 100, Used: 101}},
		{name: "available exceeds total", sample: &mem.VirtualMemoryStat{Total: 100, Available: 101}},
		{name: "free exceeds total", sample: &mem.VirtualMemoryStat{Total: 100, Free: 101}},
		{name: "free exceeds available", sample: &mem.VirtualMemoryStat{Total: 100, Available: 50, Free: 60}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			collector, err := newMemory(fakeMemoryProvider{sample: testCase.sample})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := collector.Collect(context.Background()); err == nil {
				t.Fatal("expected invalid memory sample to fail")
			}
		})
	}
}

func TestMemoryReturnsProviderErrors(t *testing.T) {
	expected := errors.New("memory query failed")
	collector, err := newMemory(fakeMemoryProvider{err: expected})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := collector.Collect(context.Background()); !errors.Is(err, expected) {
		t.Fatalf("expected wrapped provider error, got %v", err)
	}
}

func TestMemoryRejectsCancelledContext(t *testing.T) {
	collector, err := newMemory(fakeMemoryProvider{sample: &mem.VirtualMemoryStat{Total: 1}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := collector.Collect(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
}
