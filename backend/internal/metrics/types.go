package metrics

import "time"

// Measurement explicitly separates an unavailable value from a valid zero.
// Values are encoded in the unit named by the containing field.
type Measurement[T any] struct {
	Value     *T     `json:"value,omitempty"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

func Available[T any](value T) Measurement[T] {
	return Measurement[T]{Value: &value, Available: true}
}

func Unavailable[T any](reason string) Measurement[T] {
	return Measurement[T]{Available: false, Reason: reason}
}

// CPU contains percentages in [0, 100] and processor metadata from the OS provider.
// FrequencyMHz is reported provider information, not a live frequency sensor.
type CPU struct {
	Timestamp           time.Time              `json:"timestamp"`
	TotalUsagePercent   Measurement[float64]   `json:"total_usage_percent"`
	PerCoreUsagePercent Measurement[[]float64] `json:"per_core_usage_percent"`
	LogicalCores        Measurement[int]       `json:"logical_cores"`
	PhysicalCores       Measurement[int]       `json:"physical_cores"`
	ProcessorModel      Measurement[string]    `json:"processor_model"`
	FrequencyMHz        Measurement[float64]   `json:"reported_frequency_mhz"`
}

// Memory uses bytes for sizes and a percentage in [0, 100]. FreeBytes follows
// the operating-system provider's definition and is normally included in
// AvailableBytes; on Windows gopsutil reports equal free and available values.
type Memory struct {
	Timestamp      time.Time            `json:"timestamp"`
	TotalBytes     uint64               `json:"total_bytes"`
	UsedBytes      uint64               `json:"used_bytes"`
	AvailableBytes uint64               `json:"available_bytes"`
	FreeBytes      Measurement[uint64]  `json:"free_bytes"`
	UsagePercent   Measurement[float64] `json:"usage_percent"`
}

// Disk contains partition capacity readings and physical-device I/O counters.
// Capacity and I/O counters are distinct measurements and are not throughput.
type Disk struct {
	Timestamp  time.Time               `json:"timestamp"`
	Partitions []Partition             `json:"partitions"`
	Warnings   []CollectionError       `json:"warnings,omitempty"`
	DeviceIO   Measurement[[]DeviceIO] `json:"device_io"`
}

type Partition struct {
	Name       string                `json:"name"`
	MountPoint string                `json:"mount_point"`
	FileSystem string                `json:"filesystem"`
	Capacity   Measurement[Capacity] `json:"capacity"`
}

type Capacity struct {
	TotalBytes   uint64               `json:"total_bytes"`
	UsedBytes    uint64               `json:"used_bytes"`
	FreeBytes    uint64               `json:"free_bytes"`
	UsagePercent Measurement[float64] `json:"usage_percent"`
}

type DeviceIO struct {
	Device      string `json:"device"`
	ReadBytes   uint64 `json:"read_bytes"`
	WriteBytes  uint64 `json:"write_bytes"`
	ReadCount   uint64 `json:"read_count"`
	WriteCount  uint64 `json:"write_count"`
	ReadTimeMS  uint64 `json:"read_time_ms"`
	WriteTimeMS uint64 `json:"write_time_ms"`
}

// Network records byte and packet counters. Speeds are bytes/second calculated
// from successive observations; their Measurement is unavailable on a new baseline.
type Network struct {
	Timestamp  time.Time          `json:"timestamp"`
	Interfaces []NetworkInterface `json:"interfaces"`
	Warnings   []CollectionError  `json:"warnings,omitempty"`
}

type NetworkInterface struct {
	ID                     string               `json:"id"`
	Name                   string               `json:"name"`
	Index                  Measurement[int]     `json:"index"`
	Status                 Measurement[string]  `json:"status"`
	BytesReceived          uint64               `json:"bytes_received"`
	BytesSent              uint64               `json:"bytes_sent"`
	PacketsReceived        uint64               `json:"packets_received"`
	PacketsSent            uint64               `json:"packets_sent"`
	DownloadBytesPerSecond Measurement[float64] `json:"download_bytes_per_second"`
	UploadBytesPerSecond   Measurement[float64] `json:"upload_bytes_per_second"`
}

// System contains basic host information. Hostname is collected locally only;
// it is not sent to a remote service by this milestone.
type System struct {
	Timestamp       time.Time           `json:"timestamp"`
	Warnings        []CollectionError   `json:"warnings,omitempty"`
	OperatingSystem Measurement[string] `json:"operating_system"`
	OSVersion       Measurement[string] `json:"os_version"`
	Hostname        Measurement[string] `json:"hostname"`
	Architecture    Measurement[string] `json:"architecture"`
	KernelVersion   Measurement[string] `json:"kernel_version"`
	UptimeSeconds   Measurement[uint64] `json:"uptime_seconds"`
	LogicalCores    Measurement[int]    `json:"logical_cores"`
}

// Snapshot is the partial result of one collection cycle. A nil metric means its
// collector failed; independent successful metrics remain available.
type Snapshot struct {
	Timestamp time.Time         `json:"timestamp"`
	CPU       *CPU              `json:"cpu,omitempty"`
	Memory    *Memory           `json:"memory,omitempty"`
	Disk      *Disk             `json:"disk,omitempty"`
	Network   *Network          `json:"network,omitempty"`
	System    *System           `json:"system,omitempty"`
	Errors    []CollectionError `json:"errors,omitempty"`
}

type CollectionError struct {
	Collector   string `json:"collector"`
	Operation   string `json:"operation"`
	Recoverable bool   `json:"recoverable"`
	Message     string `json:"message"`
}
