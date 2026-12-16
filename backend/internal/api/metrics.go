package api

import (
	"encoding/json"
	"net/http"

	"github.com/JABIR-YASSER/devpulse/backend/internal/metrics"
)

type SnapshotSource interface {
	Load() (metrics.Snapshot, bool)
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type apiErrorResponse struct {
	Status string   `json:"status"`
	Error  apiError `json:"error"`
}

func MetricsHandler(source SnapshotSource) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		if source == nil {
			writeAPIError(w, http.StatusServiceUnavailable, "metrics_not_ready", "metrics snapshot is not ready")
			return
		}

		snapshot, available := source.Load()
		if !available {
			writeAPIError(w, http.StatusServiceUnavailable, "metrics_not_ready", "metrics snapshot is not ready")
			return
		}
		snapshot = sanitizeSnapshot(snapshot)

		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if err := json.NewEncoder(w).Encode(snapshot); err != nil {
			return
		}
	})
}

func sanitizeSnapshot(snapshot metrics.Snapshot) metrics.Snapshot {
	if snapshot.CPU != nil {
		cpu := *snapshot.CPU
		cpu.TotalUsagePercent = sanitizeMeasurement(cpu.TotalUsagePercent, "CPU utilization is unavailable.")
		cpu.PerCoreUsagePercent = sanitizeMeasurement(cpu.PerCoreUsagePercent, "Per-core CPU utilization is unavailable.")
		cpu.LogicalCores = sanitizeMeasurement(cpu.LogicalCores, "Logical CPU count is unavailable.")
		cpu.PhysicalCores = sanitizeMeasurement(cpu.PhysicalCores, "Physical CPU count is unavailable.")
		cpu.ProcessorModel = sanitizeMeasurement(cpu.ProcessorModel, "Processor information is unavailable.")
		cpu.FrequencyMHz = sanitizeMeasurement(cpu.FrequencyMHz, "Reported processor frequency is unavailable.")
		snapshot.CPU = &cpu
	}
	if snapshot.Memory != nil {
		memory := *snapshot.Memory
		memory.FreeBytes = sanitizeMeasurement(memory.FreeBytes, "Free memory is unavailable.")
		memory.UsagePercent = sanitizeMeasurement(memory.UsagePercent, "Memory utilization is unavailable.")
		snapshot.Memory = &memory
	}
	if snapshot.Disk != nil {
		disk := *snapshot.Disk
		disk.Partitions = append([]metrics.Partition(nil), disk.Partitions...)
		for index := range disk.Partitions {
			partition := &disk.Partitions[index]
			if !partition.Capacity.Available || partition.Capacity.Value == nil {
				partition.Capacity = metrics.Unavailable[metrics.Capacity]("Volume capacity is unavailable.")
				continue
			}
			capacity := *partition.Capacity.Value
			capacity.UsagePercent = sanitizeMeasurement(capacity.UsagePercent, "Volume utilization is unavailable.")
			partition.Capacity = metrics.Available(capacity)
		}
		disk.DeviceIO = sanitizeMeasurement(disk.DeviceIO, "Physical device I/O counters are unavailable.")
		disk.Warnings = sanitizeCollectionErrors(disk.Warnings)
		snapshot.Disk = &disk
	}
	if snapshot.Network != nil {
		network := *snapshot.Network
		network.Interfaces = append([]metrics.NetworkInterface(nil), network.Interfaces...)
		for index := range network.Interfaces {
			iface := &network.Interfaces[index]
			iface.Index = sanitizeMeasurement(iface.Index, "Network interface index is unavailable.")
			iface.Status = sanitizeMeasurement(iface.Status, "Network interface status is unavailable.")
			iface.DownloadBytesPerSecond = sanitizeNetworkRate(iface.DownloadBytesPerSecond)
			iface.UploadBytesPerSecond = sanitizeNetworkRate(iface.UploadBytesPerSecond)
		}
		network.Warnings = sanitizeCollectionErrors(network.Warnings)
		snapshot.Network = &network
	}
	if snapshot.System != nil {
		system := *snapshot.System
		system.OperatingSystem = sanitizeMeasurement(system.OperatingSystem, "Operating system information is unavailable.")
		system.OSVersion = sanitizeMeasurement(system.OSVersion, "Operating system version is unavailable.")
		system.Hostname = metrics.Unavailable[string]("Hostname is not exposed by this endpoint.")
		system.Architecture = sanitizeMeasurement(system.Architecture, "System architecture is unavailable.")
		system.KernelVersion = metrics.Unavailable[string]("Kernel version is not exposed by this endpoint.")
		system.UptimeSeconds = sanitizeMeasurement(system.UptimeSeconds, "System uptime is unavailable.")
		system.LogicalCores = sanitizeMeasurement(system.LogicalCores, "Logical CPU count is unavailable.")
		system.Warnings = sanitizeCollectionErrors(system.Warnings)
		snapshot.System = &system
	}
	snapshot.Errors = sanitizeCollectionErrors(snapshot.Errors)
	return snapshot
}

func sanitizeMeasurement[T any](measurement metrics.Measurement[T], safeReason string) metrics.Measurement[T] {
	if !measurement.Available {
		return metrics.Unavailable[T](safeReason)
	}
	return measurement
}

func sanitizeNetworkRate(measurement metrics.Measurement[float64]) metrics.Measurement[float64] {
	if measurement.Available {
		return measurement
	}
	switch measurement.Reason {
	case "initializing interface baseline", "interface is down", "interface counters reset; baseline re-established", "elapsed time must be positive":
		return metrics.Unavailable[float64](measurement.Reason)
	default:
		return metrics.Unavailable[float64]("Network throughput is unavailable.")
	}
}

func sanitizeCollectionErrors(items []metrics.CollectionError) []metrics.CollectionError {
	if len(items) == 0 {
		return nil
	}
	safe := make([]metrics.CollectionError, len(items))
	for index, item := range items {
		safe[index] = sanitizeCollectionError(item)
	}
	return safe
}

func sanitizeCollectionError(item metrics.CollectionError) metrics.CollectionError {
	item.Operation = "collect"
	switch item.Collector {
	case "cpu", "memory", "disk", "network", "system":
	default:
		item.Collector = "monitoring"
	}
	item.Message = "One or more system measurements are unavailable."
	switch item.Collector {
	case "cpu":
		item.Message = "CPU measurements are partially unavailable."
	case "memory":
		item.Message = "Memory measurements are unavailable."
	case "disk":
		item.Message = "Disk measurements are partially unavailable."
	case "network":
		item.Message = "Network measurements are partially unavailable."
	case "system":
		item.Message = "System information is partially unavailable."
	}
	return item
}

func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(apiErrorResponse{
		Status: "error",
		Error:  apiError{Code: code, Message: message},
	})
}
