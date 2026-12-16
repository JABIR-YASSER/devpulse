package collector

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
)

type fakeCPUProvider struct {
	percent     []float64
	percentErr  error
	info        []cpu.InfoStat
	infoErr     error
	logical     int
	logicalErr  error
	physical    int
	physicalErr error
	interval    time.Duration
	perCPU      bool
	started     chan struct{}
	waitForStop bool
}

func (p *fakeCPUProvider) PercentWithContext(ctx context.Context, interval time.Duration, perCPU bool) ([]float64, error) {
	p.interval = interval
	p.perCPU = perCPU
	if p.started != nil {
		close(p.started)
	}
	if p.waitForStop {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return p.percent, p.percentErr
}

func (p *fakeCPUProvider) InfoWithContext(context.Context) ([]cpu.InfoStat, error) {
	return p.info, p.infoErr
}

func (p *fakeCPUProvider) CountsWithContext(_ context.Context, logical bool) (int, error) {
	if logical {
		return p.logical, p.logicalErr
	}
	return p.physical, p.physicalErr
}

func TestNewCPURejectsInvalidSamplingInterval(t *testing.T) {
	for _, interval := range []time.Duration{0, -time.Second} {
		if _, err := newCPU(&fakeCPUProvider{}, interval); err == nil {
			t.Fatalf("expected an error for interval %s", interval)
		}
	}
}

func TestCPUCollectsAndNormalizesSample(t *testing.T) {
	provider := &fakeCPUProvider{
		percent:  []float64{20, 40, 60},
		info:     []cpu.InfoStat{{ModelName: "Test CPU", Mhz: 3200}},
		logical:  3,
		physical: 2,
	}
	collector, err := newCPU(provider, 250*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	fixedTime := time.Date(2026, 12, 10, 12, 0, 0, 0, time.FixedZone("test", 1))
	collector.now = func() time.Time { return fixedTime }

	got, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if provider.interval != 250*time.Millisecond || !provider.perCPU {
		t.Fatalf("sampling call = (%s, perCPU=%t), want (%s, true)", provider.interval, provider.perCPU, 250*time.Millisecond)
	}
	if !got.Timestamp.Equal(fixedTime.UTC()) {
		t.Fatalf("timestamp = %s, want UTC %s", got.Timestamp, fixedTime.UTC())
	}
	if !got.TotalUsagePercent.Available || got.TotalUsagePercent.Value == nil || *got.TotalUsagePercent.Value != 40 {
		t.Fatalf("unexpected total usage: %+v", got.TotalUsagePercent)
	}
	if !got.PerCoreUsagePercent.Available || len(*got.PerCoreUsagePercent.Value) != 3 {
		t.Fatalf("unexpected per-core usage: %+v", got.PerCoreUsagePercent)
	}
	if got.ProcessorModel.Value == nil || *got.ProcessorModel.Value != "Test CPU" {
		t.Fatalf("unexpected processor model: %+v", got.ProcessorModel)
	}
	if got.FrequencyMHz.Value == nil || *got.FrequencyMHz.Value != 3200 {
		t.Fatalf("unexpected reported frequency: %+v", got.FrequencyMHz)
	}
}

func TestCPURejectsInvalidUtilization(t *testing.T) {
	for _, value := range []float64{-1, 101, math.NaN(), math.Inf(1)} {
		provider := &fakeCPUProvider{percent: []float64{value}}
		collector, err := newCPU(provider, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := collector.Collect(context.Background()); err == nil {
			t.Errorf("expected invalid utilization %v to fail", value)
		}
	}
}

func TestCPUReportsUnavailableMetadataWithoutFailingSample(t *testing.T) {
	provider := &fakeCPUProvider{
		percent:  []float64{0},
		infoErr:  errors.New("not supported"),
		logical:  1,
		physical: 0,
	}
	collector, err := newCPU(provider, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	got, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalUsagePercent.Value == nil || *got.TotalUsagePercent.Value != 0 {
		t.Fatalf("zero percent must remain a valid measurement: %+v", got.TotalUsagePercent)
	}
	if got.ProcessorModel.Available || got.FrequencyMHz.Available || got.PhysicalCores.Available {
		t.Fatalf("expected unavailable metadata to be marked unavailable: %+v", got)
	}
}

func TestCPUPropagatesCancellation(t *testing.T) {
	provider := &fakeCPUProvider{percentErr: context.Canceled}
	collector, err := newCPU(provider, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := collector.Collect(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
}

func TestCPUCollectStopsWhenSamplingContextIsCanceled(t *testing.T) {
	provider := &fakeCPUProvider{started: make(chan struct{}), waitForStop: true}
	collector, err := newCPU(provider, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, collectErr := collector.Collect(ctx)
		done <- collectErr
	}()

	select {
	case <-provider.started:
	case <-time.After(2 * time.Second):
		t.Fatal("CPU sampling did not start")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context cancellation during the sampling interval, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("CPU sampling did not stop promptly after cancellation")
	}
}
