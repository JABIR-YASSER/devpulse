package collector

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"

	"github.com/JABIR-YASSER/devpulse/backend/internal/metrics"
)

type cpuProvider interface {
	PercentWithContext(context.Context, time.Duration, bool) ([]float64, error)
	InfoWithContext(context.Context) ([]cpu.InfoStat, error)
	CountsWithContext(context.Context, bool) (int, error)
}

type gopsutilCPUProvider struct{}

func (gopsutilCPUProvider) PercentWithContext(ctx context.Context, interval time.Duration, perCPU bool) ([]float64, error) {
	return cpu.PercentWithContext(ctx, interval, perCPU)
}

func (gopsutilCPUProvider) InfoWithContext(ctx context.Context) ([]cpu.InfoStat, error) {
	return cpu.InfoWithContext(ctx)
}

func (gopsutilCPUProvider) CountsWithContext(ctx context.Context, logical bool) (int, error) {
	return cpu.CountsWithContext(ctx, logical)
}

type CPU struct {
	provider cpuProvider
	interval time.Duration
	now      func() time.Time
}

func NewCPU(interval time.Duration) (*CPU, error) {
	return newCPU(gopsutilCPUProvider{}, interval)
}

func newCPU(provider cpuProvider, interval time.Duration) (*CPU, error) {
	if provider == nil {
		return nil, errors.New("cpu collector provider is nil")
	}
	if interval <= 0 {
		return nil, fmt.Errorf("cpu sampling interval must be positive: %s", interval)
	}

	return &CPU{provider: provider, interval: interval, now: time.Now}, nil
}

func (c *CPU) Collect(ctx context.Context) (metrics.CPU, error) {
	if err := ctx.Err(); err != nil {
		return metrics.CPU{}, fmt.Errorf("cpu collect: %w", err)
	}

	perCore, err := c.provider.PercentWithContext(ctx, c.interval, true)
	if err != nil {
		return metrics.CPU{}, fmt.Errorf("cpu utilization sample: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return metrics.CPU{}, fmt.Errorf("cpu collect: %w", err)
	}
	if len(perCore) == 0 {
		return metrics.CPU{}, errors.New("cpu utilization sample returned no cores")
	}

	total := 0.0
	for core, usage := range perCore {
		if math.IsNaN(usage) || math.IsInf(usage, 0) || usage < 0 || usage > 100 {
			return metrics.CPU{}, fmt.Errorf("cpu utilization for core %d is outside [0, 100]: %v", core, usage)
		}
		total += usage
	}
	total /= float64(len(perCore))

	result := metrics.CPU{
		Timestamp:           c.now().UTC(),
		TotalUsagePercent:   metrics.Available(total),
		PerCoreUsagePercent: metrics.Available(append([]float64(nil), perCore...)),
	}

	if count, countErr := c.provider.CountsWithContext(ctx, true); countErr == nil && count > 0 {
		result.LogicalCores = metrics.Available(count)
	} else if countErr != nil {
		result.LogicalCores = metrics.Unavailable[int](countErr.Error())
	} else {
		result.LogicalCores = metrics.Unavailable[int]("provider returned no logical CPUs")
	}

	if count, countErr := c.provider.CountsWithContext(ctx, false); countErr == nil && count > 0 {
		result.PhysicalCores = metrics.Available(count)
	} else if countErr != nil {
		result.PhysicalCores = metrics.Unavailable[int](countErr.Error())
	} else {
		result.PhysicalCores = metrics.Unavailable[int]("physical CPU count is unsupported")
	}

	info, infoErr := c.provider.InfoWithContext(ctx)
	if infoErr != nil {
		result.ProcessorModel = metrics.Unavailable[string](infoErr.Error())
		result.FrequencyMHz = metrics.Unavailable[float64](infoErr.Error())
	} else {
		model := ""
		frequency := 0.0
		for _, item := range info {
			if model == "" && item.ModelName != "" {
				model = item.ModelName
			}
			if item.Mhz > frequency && !math.IsNaN(item.Mhz) && !math.IsInf(item.Mhz, 0) {
				frequency = item.Mhz
			}
		}
		if model == "" {
			result.ProcessorModel = metrics.Unavailable[string]("processor model is unavailable")
		} else {
			result.ProcessorModel = metrics.Available(model)
		}
		if frequency <= 0 {
			result.FrequencyMHz = metrics.Unavailable[float64]("reported processor frequency is unavailable")
		} else {
			result.FrequencyMHz = metrics.Available(frequency)
		}
	}

	if err := ctx.Err(); err != nil {
		return metrics.CPU{}, fmt.Errorf("cpu metadata: %w", err)
	}
	return result, nil
}
