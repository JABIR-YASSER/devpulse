package collector

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/shirou/gopsutil/v4/mem"

	"github.com/JABIR-YASSER/devpulse/backend/internal/metrics"
)

type memoryProvider interface {
	VirtualMemoryWithContext(context.Context) (*mem.VirtualMemoryStat, error)
}

type gopsutilMemoryProvider struct{}

func (gopsutilMemoryProvider) VirtualMemoryWithContext(ctx context.Context) (*mem.VirtualMemoryStat, error) {
	return mem.VirtualMemoryWithContext(ctx)
}

type Memory struct {
	provider memoryProvider
	now      func() time.Time
}

func NewMemory() *Memory {
	return &Memory{provider: gopsutilMemoryProvider{}, now: time.Now}
}

func newMemory(provider memoryProvider) (*Memory, error) {
	if provider == nil {
		return nil, errors.New("memory collector provider is nil")
	}
	return &Memory{provider: provider, now: time.Now}, nil
}

func (c *Memory) Collect(ctx context.Context) (metrics.Memory, error) {
	if err := ctx.Err(); err != nil {
		return metrics.Memory{}, fmt.Errorf("memory collect: %w", err)
	}

	sample, err := c.provider.VirtualMemoryWithContext(ctx)
	if err != nil {
		return metrics.Memory{}, fmt.Errorf("memory read virtual memory: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return metrics.Memory{}, fmt.Errorf("memory collect: %w", err)
	}
	if sample == nil {
		return metrics.Memory{}, errors.New("memory provider returned a nil sample")
	}
	if sample.Total == 0 {
		return metrics.Memory{}, errors.New("memory total is unavailable or zero")
	}
	if sample.Used > sample.Total {
		return metrics.Memory{}, fmt.Errorf("memory used bytes %d exceed total bytes %d", sample.Used, sample.Total)
	}
	if sample.Available > sample.Total {
		return metrics.Memory{}, fmt.Errorf("memory available bytes %d exceed total bytes %d", sample.Available, sample.Total)
	}
	if sample.Free > sample.Total {
		return metrics.Memory{}, fmt.Errorf("memory free bytes %d exceed total bytes %d", sample.Free, sample.Total)
	}
	if sample.Free > sample.Available {
		return metrics.Memory{}, fmt.Errorf("memory free bytes %d exceed available bytes %d", sample.Free, sample.Available)
	}

	usage := float64(sample.Used) / float64(sample.Total) * 100
	if math.IsNaN(usage) || math.IsInf(usage, 0) || usage < 0 || usage > 100 {
		return metrics.Memory{}, fmt.Errorf("memory utilization is outside [0, 100]: %v", usage)
	}

	return metrics.Memory{
		Timestamp:      c.now().UTC(),
		TotalBytes:     sample.Total,
		UsedBytes:      sample.Used,
		AvailableBytes: sample.Available,
		FreeBytes:      metrics.Available(sample.Free),
		UsagePercent:   metrics.Available(usage),
	}, nil
}
