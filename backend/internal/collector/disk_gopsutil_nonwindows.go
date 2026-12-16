//go:build !windows

package collector

import (
	"context"

	"github.com/shirou/gopsutil/v4/disk"
)

type gopsutilDiskProvider struct{}

func newPlatformDiskProvider() diskProvider { return gopsutilDiskProvider{} }

func (gopsutilDiskProvider) PartitionsWithContext(ctx context.Context, all bool) ([]diskPartitionStat, error) {
	partitions, err := disk.PartitionsWithContext(ctx, all)
	result := make([]diskPartitionStat, 0, len(partitions))
	for _, partition := range partitions {
		result = append(result, diskPartitionStat{
			Device: partition.Device, Mountpoint: partition.Mountpoint, Fstype: partition.Fstype,
		})
	}
	return result, err
}

func (gopsutilDiskProvider) UsageWithContext(ctx context.Context, path string) (*diskUsageStat, error) {
	usage, err := disk.UsageWithContext(ctx, path)
	if err != nil || usage == nil {
		return nil, err
	}
	return &diskUsageStat{Total: usage.Total, Used: usage.Used, Free: usage.Free}, nil
}

func (gopsutilDiskProvider) IOCountersWithContext(ctx context.Context, names ...string) (map[string]diskIOCounter, error) {
	counters, err := disk.IOCountersWithContext(diskIOContext(ctx), names...)
	if err != nil {
		return nil, err
	}
	result := make(map[string]diskIOCounter, len(counters))
	for name, counter := range counters {
		result[name] = diskIOCounter{
			Name: counter.Name, ReadBytes: counter.ReadBytes, WriteBytes: counter.WriteBytes,
			ReadCount: counter.ReadCount, WriteCount: counter.WriteCount,
			ReadTime: counter.ReadTime, WriteTime: counter.WriteTime,
		}
	}
	return result, nil
}

func diskIOContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, disk.WillBeDeletedOptInWindowsIOTimeMs, true)
}
