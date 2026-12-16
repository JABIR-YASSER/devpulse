package collector

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeDiskProvider struct {
	partitions   []diskPartitionStat
	partitionErr error
	usages       map[string]*diskUsageStat
	usageErrors  map[string]error
	ioCounters   map[string]diskIOCounter
	ioErr        error
}

func (p fakeDiskProvider) PartitionsWithContext(context.Context, bool) ([]diskPartitionStat, error) {
	return p.partitions, p.partitionErr
}

func (p fakeDiskProvider) UsageWithContext(_ context.Context, path string) (*diskUsageStat, error) {
	if err := p.usageErrors[path]; err != nil {
		return nil, err
	}
	return p.usages[path], nil
}

func (p fakeDiskProvider) IOCountersWithContext(context.Context, ...string) (map[string]diskIOCounter, error) {
	return p.ioCounters, p.ioErr
}

func TestNormalizeCapacity(t *testing.T) {
	got, err := normalizeCapacity(&diskUsageStat{Total: 1000, Used: 600, Free: 400})
	if err != nil {
		t.Fatal(err)
	}
	if got.UsagePercent.Value == nil || *got.UsagePercent.Value != 60 {
		t.Fatalf("unexpected capacity percentage: %+v", got.UsagePercent)
	}
	if got.TotalBytes != 1000 || got.UsedBytes != 600 || got.FreeBytes != 400 {
		t.Fatalf("unexpected capacity bytes: %+v", got)
	}
}

func TestNormalizeCapacityRejectsInvalidTotals(t *testing.T) {
	for _, sample := range []*diskUsageStat{
		nil,
		{Total: 0},
		{Total: 10, Used: 11, Free: 0},
		{Total: 10, Used: 7, Free: 4},
	} {
		if _, err := normalizeCapacity(sample); err == nil {
			t.Errorf("expected invalid sample %+v to fail", sample)
		}
	}
}

func TestDiskCollectsPartitionsAndDeviceCounters(t *testing.T) {
	provider := fakeDiskProvider{
		partitions: []diskPartitionStat{
			{Device: "C:", Mountpoint: "C:\\", Fstype: "NTFS"},
		},
		usages: map[string]*diskUsageStat{
			"C:\\": {Total: 1000, Used: 250, Free: 750},
		},
		ioCounters: map[string]diskIOCounter{
			"C:": {Name: "PhysicalDrive0", ReadBytes: 1024, WriteBytes: 512, ReadCount: 4, WriteCount: 2},
		},
	}
	collector, err := newDisk(provider)
	if err != nil {
		t.Fatal(err)
	}
	fixedTime := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	collector.now = func() time.Time { return fixedTime }

	got, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Partitions) != 1 || !got.Partitions[0].Capacity.Available {
		t.Fatalf("unexpected partitions: %+v", got.Partitions)
	}
	if got.Timestamp != fixedTime {
		t.Fatalf("timestamp = %s, want %s", got.Timestamp, fixedTime)
	}
	if got.DeviceIO.Value == nil || len(*got.DeviceIO.Value) != 1 || (*got.DeviceIO.Value)[0].ReadBytes != 1024 {
		t.Fatalf("unexpected device I/O: %+v", got.DeviceIO)
	}
}

func TestDiskKeepsUnavailableVolumeAndOtherPartitions(t *testing.T) {
	provider := fakeDiskProvider{
		partitions: []diskPartitionStat{
			{Device: "C:", Mountpoint: "C:\\"},
			{Device: "D:", Mountpoint: "D:\\"},
		},
		usages: map[string]*diskUsageStat{
			"C:\\": {Total: 100, Used: 50, Free: 50},
		},
		usageErrors: map[string]error{"D:\\": errors.New("volume unavailable")},
	}
	collector, err := newDisk(provider)
	if err != nil {
		t.Fatal(err)
	}
	got, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Partitions) != 2 || !got.Partitions[0].Capacity.Available || got.Partitions[1].Capacity.Available {
		t.Fatalf("did not preserve partial partition result: %+v", got.Partitions)
	}
	if len(got.Warnings) != 1 {
		t.Fatalf("expected one recoverable warning, got %+v", got.Warnings)
	}
	if got.DeviceIO.Available {
		t.Fatal("missing I/O counters should be unavailable, not zero")
	}
}

func TestDiskReturnsEnumerationFailureWhenNoPartitionsAreAvailable(t *testing.T) {
	collector, err := newDisk(fakeDiskProvider{partitionErr: errors.New("enumeration failed")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := collector.Collect(context.Background()); err == nil {
		t.Fatal("expected partition enumeration error")
	}
}
