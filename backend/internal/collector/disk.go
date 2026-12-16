package collector

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/JABIR-YASSER/devpulse/backend/internal/metrics"
)

type diskPartitionStat struct {
	Device          string
	Mountpoint      string
	Fstype          string
	UsagePath       string
	MountPathsError error
	FilesystemError error
}

type diskUsageStat struct {
	Total uint64
	Used  uint64
	Free  uint64
}

type diskIOCounter struct {
	Name       string
	ReadBytes  uint64
	WriteBytes uint64
	ReadCount  uint64
	WriteCount uint64
	ReadTime   uint64
	WriteTime  uint64
}

type diskProvider interface {
	PartitionsWithContext(context.Context, bool) ([]diskPartitionStat, error)
	UsageWithContext(context.Context, string) (*diskUsageStat, error)
	IOCountersWithContext(context.Context, ...string) (map[string]diskIOCounter, error)
}

type Disk struct {
	provider diskProvider
	now      func() time.Time
}

func NewDisk() *Disk {
	return &Disk{provider: newPlatformDiskProvider(), now: time.Now}
}

func newDisk(provider diskProvider) (*Disk, error) {
	if provider == nil {
		return nil, errors.New("disk collector provider is nil")
	}
	return &Disk{provider: provider, now: time.Now}, nil
}

func (c *Disk) Collect(ctx context.Context) (metrics.Disk, error) {
	if err := ctx.Err(); err != nil {
		return metrics.Disk{}, fmt.Errorf("disk collect: %w", err)
	}

	partitions, partitionErr := c.provider.PartitionsWithContext(ctx, true)
	if err := ctx.Err(); err != nil {
		return metrics.Disk{}, fmt.Errorf("disk enumerate partitions: %w", err)
	}
	if partitionErr != nil && len(partitions) == 0 {
		return metrics.Disk{}, fmt.Errorf("disk enumerate partitions: %w", partitionErr)
	}

	result := metrics.Disk{
		Timestamp:  c.now().UTC(),
		Partitions: make([]metrics.Partition, 0, len(partitions)),
	}
	if partitionErr != nil {
		result.Warnings = append(result.Warnings, metrics.CollectionError{
			Collector: "disk", Operation: "enumerate partitions", Recoverable: true, Message: partitionErr.Error(),
		})
	}

	for _, partition := range partitions {
		if err := ctx.Err(); err != nil {
			return metrics.Disk{}, fmt.Errorf("disk collect partition %q: %w", partition.Mountpoint, err)
		}
		if partition.MountPathsError != nil {
			result.Warnings = append(result.Warnings, metrics.CollectionError{
				Collector: "disk", Operation: "read volume mount paths", Recoverable: true, Message: partition.MountPathsError.Error(),
			})
		}
		if partition.FilesystemError != nil {
			result.Warnings = append(result.Warnings, metrics.CollectionError{
				Collector: "disk", Operation: "read filesystem information", Recoverable: true, Message: partition.FilesystemError.Error(),
			})
		}
		item := metrics.Partition{
			Name:       partition.Device,
			MountPoint: partition.Mountpoint,
			FileSystem: partition.Fstype,
		}
		usagePath := partition.UsagePath
		if usagePath == "" {
			usagePath = partition.Mountpoint
		}
		usage, err := c.provider.UsageWithContext(ctx, usagePath)
		if err != nil {
			if ctx.Err() != nil {
				return metrics.Disk{}, fmt.Errorf("disk read usage for %q: %w", usagePath, ctx.Err())
			}
			item.Capacity = metrics.Unavailable[metrics.Capacity]("partition usage query failed")
			result.Warnings = append(result.Warnings, metrics.CollectionError{
				Collector: "disk", Operation: "read partition usage", Recoverable: true, Message: err.Error(),
			})
		} else if capacity, capacityErr := normalizeCapacity(usage); capacityErr != nil {
			item.Capacity = metrics.Unavailable[metrics.Capacity](capacityErr.Error())
			result.Warnings = append(result.Warnings, metrics.CollectionError{
				Collector: "disk", Operation: "normalize partition usage", Recoverable: true, Message: capacityErr.Error(),
			})
		} else {
			item.Capacity = metrics.Available(capacity)
		}
		result.Partitions = append(result.Partitions, item)
	}

	ioCounters, ioErr := c.provider.IOCountersWithContext(ctx)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return metrics.Disk{}, fmt.Errorf("disk read I/O counters: %w", ctxErr)
	}
	if ioErr != nil {
		result.DeviceIO = metrics.Unavailable[[]metrics.DeviceIO]("physical-device I/O counters are unavailable")
		result.Warnings = append(result.Warnings, metrics.CollectionError{
			Collector: "disk", Operation: "read I/O counters", Recoverable: true, Message: ioErr.Error(),
		})
	} else if len(ioCounters) == 0 {
		result.DeviceIO = metrics.Unavailable[[]metrics.DeviceIO]("provider returned no physical-device I/O counters")
	} else {
		names := make([]string, 0, len(ioCounters))
		for name := range ioCounters {
			names = append(names, name)
		}
		sort.Strings(names)
		devices := make([]metrics.DeviceIO, 0, len(names))
		for _, name := range names {
			counter := ioCounters[name]
			device := counter.Name
			if device == "" {
				device = name
			}
			devices = append(devices, metrics.DeviceIO{
				Device: device, ReadBytes: counter.ReadBytes, WriteBytes: counter.WriteBytes,
				ReadCount: counter.ReadCount, WriteCount: counter.WriteCount,
				ReadTimeMS: counter.ReadTime, WriteTimeMS: counter.WriteTime,
			})
		}
		result.DeviceIO = metrics.Available(devices)
	}

	return result, nil
}

func normalizeCapacity(usage *diskUsageStat) (metrics.Capacity, error) {
	if usage == nil {
		return metrics.Capacity{}, errors.New("partition usage is unavailable")
	}
	if usage.Total == 0 {
		return metrics.Capacity{}, errors.New("partition total capacity is zero")
	}
	if usage.Free > usage.Total || usage.Used > usage.Total {
		return metrics.Capacity{}, fmt.Errorf("partition capacity is inconsistent: used=%d free=%d total=%d", usage.Used, usage.Free, usage.Total)
	}
	if usage.Used > usage.Total-usage.Free {
		return metrics.Capacity{}, fmt.Errorf("partition used and free capacity exceed total: used=%d free=%d total=%d", usage.Used, usage.Free, usage.Total)
	}
	percent := float64(usage.Used) / float64(usage.Total) * 100
	if math.IsNaN(percent) || math.IsInf(percent, 0) || percent < 0 || percent > 100 {
		return metrics.Capacity{}, fmt.Errorf("partition usage percent is outside [0, 100]: %v", percent)
	}
	return metrics.Capacity{
		TotalBytes: usage.Total, UsedBytes: usage.Used, FreeBytes: usage.Free,
		UsagePercent: metrics.Available(percent),
	}, nil
}
