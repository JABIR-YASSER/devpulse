package collector

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/host"

	"github.com/JABIR-YASSER/devpulse/backend/internal/metrics"
)

type systemProvider interface {
	InfoWithContext(context.Context) (*host.InfoStat, error)
	LogicalCPUCountWithContext(context.Context) (int, error)
}

type gopsutilSystemProvider struct{}

func (gopsutilSystemProvider) InfoWithContext(ctx context.Context) (*host.InfoStat, error) {
	return host.InfoWithContext(ctx)
}

func (gopsutilSystemProvider) LogicalCPUCountWithContext(ctx context.Context) (int, error) {
	return cpu.CountsWithContext(ctx, true)
}

type System struct {
	provider systemProvider
	now      func() time.Time
}

func NewSystem() *System {
	return &System{provider: gopsutilSystemProvider{}, now: time.Now}
}

func newSystem(provider systemProvider) (*System, error) {
	if provider == nil {
		return nil, errors.New("system collector provider is nil")
	}
	return &System{provider: provider, now: time.Now}, nil
}

func (c *System) Collect(ctx context.Context) (metrics.System, error) {
	if err := ctx.Err(); err != nil {
		return metrics.System{}, fmt.Errorf("system collect: %w", err)
	}

	result := metrics.System{
		Timestamp:       c.now().UTC(),
		OperatingSystem: metrics.Available(runtime.GOOS),
		OSVersion:       metrics.Unavailable[string]("operating system version is unavailable"),
		Hostname:        metrics.Unavailable[string]("hostname is unavailable"),
		Architecture:    metrics.Available(runtime.GOARCH),
		KernelVersion:   metrics.Unavailable[string]("kernel version is unavailable"),
		UptimeSeconds:   metrics.Unavailable[uint64]("system uptime is unavailable"),
		LogicalCores:    metrics.Unavailable[int]("logical CPU count is unavailable"),
	}

	info, infoErr := c.provider.InfoWithContext(ctx)
	if err := ctx.Err(); err != nil {
		return metrics.System{}, fmt.Errorf("system read host information: %w", err)
	}
	if infoErr != nil {
		result.Warnings = append(result.Warnings, metrics.CollectionError{
			Collector: "system", Operation: "read host information", Recoverable: true, Message: infoErr.Error(),
		})
	} else if info == nil {
		result.Warnings = append(result.Warnings, metrics.CollectionError{
			Collector: "system", Operation: "read host information", Recoverable: true, Message: "provider returned a nil sample",
		})
	} else {
		if info.OS != "" {
			result.OperatingSystem = metrics.Available(info.OS)
		}
		version := info.PlatformVersion
		if version != "" {
			result.OSVersion = metrics.Available(version)
		}
		if info.Hostname != "" {
			result.Hostname = metrics.Available(info.Hostname)
		}
		if info.KernelArch != "" {
			result.Architecture = metrics.Available(info.KernelArch)
		}
		if info.KernelVersion != "" {
			result.KernelVersion = metrics.Available(info.KernelVersion)
		}
		result.UptimeSeconds = metrics.Available(info.Uptime)
	}

	count, countErr := c.provider.LogicalCPUCountWithContext(ctx)
	if err := ctx.Err(); err != nil {
		return metrics.System{}, fmt.Errorf("system read logical CPU count: %w", err)
	}
	if countErr != nil {
		result.Warnings = append(result.Warnings, metrics.CollectionError{
			Collector: "system", Operation: "read logical CPU count", Recoverable: true, Message: countErr.Error(),
		})
	} else if count > 0 {
		result.LogicalCores = metrics.Available(count)
	} else {
		result.Warnings = append(result.Warnings, metrics.CollectionError{
			Collector: "system", Operation: "read logical CPU count", Recoverable: true, Message: "provider returned no logical CPUs",
		})
	}
	return result, nil
}
