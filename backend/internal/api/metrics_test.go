package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/JABIR-YASSER/devpulse/backend/internal/metrics"
	"github.com/JABIR-YASSER/devpulse/backend/internal/monitoring"
)

func TestMetricsHandlerReturnsLatestSnapshotAndRedactsHostname(t *testing.T) {
	store := monitoring.NewSnapshotStore()
	store.Store(metrics.Snapshot{
		Timestamp: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC),
		CPU: &metrics.CPU{
			TotalUsagePercent:   metrics.Available(34.5),
			PerCoreUsagePercent: metrics.Available([]float64{30, 39}),
		},
		Memory: &metrics.Memory{
			TotalBytes: 1000, UsedBytes: 400, AvailableBytes: 600,
			UsagePercent: metrics.Available(40.0),
		},
		Disk: &metrics.Disk{Partitions: []metrics.Partition{{
			MountPoint: "C:\\", Capacity: metrics.Available(metrics.Capacity{
				TotalBytes: 10000, UsedBytes: 2500, FreeBytes: 7500,
				UsagePercent: metrics.Available(25.0),
			}),
		}}},
		Network: &metrics.Network{Interfaces: []metrics.NetworkInterface{{
			ID: "index:4", Name: "Ethernet",
			DownloadBytesPerSecond: metrics.Available(1200.0),
			UploadBytesPerSecond:   metrics.Available(200.0),
		}}},
		System: &metrics.System{
			OperatingSystem: metrics.Available("windows"),
			Architecture:    metrics.Available("amd64"),
			Hostname:        metrics.Available("private-host-name"),
			KernelVersion:   metrics.Available("private-kernel-version"),
		},
		Errors: []metrics.CollectionError{{
			Collector: "gpu", Operation: "collect", Recoverable: true, Message: "unsupported",
		}},
	})

	request := httptest.NewRequest(http.MethodGet, "/api/v1/metrics", nil)
	response := httptest.NewRecorder()
	NewRouter(store).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("metrics response must not be cached")
	}
	var got metrics.Snapshot
	if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.CPU == nil || got.CPU.TotalUsagePercent.Value == nil || *got.CPU.TotalUsagePercent.Value != 34.5 {
		t.Fatalf("CPU readings were not returned: %+v", got.CPU)
	}
	if got.Memory == nil || got.Memory.UsagePercent.Value == nil || *got.Memory.UsagePercent.Value != 40 {
		t.Fatalf("memory readings were not returned: %+v", got.Memory)
	}
	if got.Disk == nil || len(got.Disk.Partitions) != 1 || got.Network == nil || len(got.Network.Interfaces) != 1 {
		t.Fatalf("disk or network readings were not returned: disk=%+v network=%+v", got.Disk, got.Network)
	}
	if got.System == nil || got.System.OperatingSystem.Value == nil || *got.System.OperatingSystem.Value != "windows" {
		t.Fatalf("system readings were not returned: %+v", got.System)
	}
	if len(got.Errors) != 1 {
		t.Fatalf("partial collection errors were not preserved: %+v", got.Errors)
	}
	if got.System.Hostname.Available || got.System.Hostname.Value != nil {
		t.Fatalf("hostname was not redacted: %+v", got.System.Hostname)
	}
	if got.System.KernelVersion.Available || got.System.KernelVersion.Value != nil {
		t.Fatalf("kernel version was not redacted: %+v", got.System.KernelVersion)
	}
	if strings.Contains(response.Body.String(), "private-host-name") {
		t.Fatal("API exposed the locally collected hostname")
	}
	if strings.Contains(response.Body.String(), "private-kernel-version") {
		t.Fatal("API exposed unnecessary kernel version detail")
	}
}

func TestMetricsHandlerReturnsServiceUnavailableBeforeFirstSnapshot(t *testing.T) {
	store := monitoring.NewSnapshotStore()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/metrics", nil)
	response := httptest.NewRecorder()

	NewRouter(store).ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
	var body apiErrorResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if body.Status != "error" || body.Error.Code != "metrics_not_ready" {
		t.Fatalf("unexpected error response: %+v", body)
	}
}

func TestMetricsHandlerPreservesPartialSnapshotsAndCollectionErrors(t *testing.T) {
	store := monitoring.NewSnapshotStore()
	store.Store(metrics.Snapshot{
		Timestamp: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC),
		CPU:       &metrics.CPU{TotalUsagePercent: metrics.Available(0.0)},
		Errors: []metrics.CollectionError{{
			Collector: "memory", Operation: "collect", Recoverable: true, Message: "provider unavailable",
		}},
	})
	request := httptest.NewRequest(http.MethodGet, "/api/v1/metrics", nil)
	response := httptest.NewRecorder()

	NewRouter(store).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	var got metrics.Snapshot
	if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.CPU == nil || got.Memory != nil || len(got.Errors) != 1 || got.Errors[0].Collector != "memory" {
		t.Fatalf("partial collection result was not preserved: %+v", got)
	}
}

func TestMetricsHandlerSanitizesProviderDiagnostics(t *testing.T) {
	store := monitoring.NewSnapshotStore()
	store.Store(metrics.Snapshot{
		Timestamp: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC),
		CPU: &metrics.CPU{
			ProcessorModel: metrics.Unavailable[string]("SECRET_DIAGNOSTIC_9F0A"),
		},
		Disk: &metrics.Disk{
			Partitions: []metrics.Partition{{
				Name: "C:", MountPoint: "C:\\",
				Capacity: metrics.Unavailable[metrics.Capacity]("SECRET_DIAGNOSTIC_9F0A"),
			}},
			Warnings: []metrics.CollectionError{{
				Collector: "disk", Operation: "read partition usage", Recoverable: true,
				Message: "SECRET_DIAGNOSTIC_9F0A",
			}},
		},
		System: &metrics.System{
			Warnings: []metrics.CollectionError{{
				Collector: "system", Operation: "read host information", Recoverable: true,
				Message: "SECRET_DIAGNOSTIC_9F0A",
			}},
		},
		Errors: []metrics.CollectionError{{
			Collector: "disk", Operation: "collect", Recoverable: true,
			Message: "SECRET_DIAGNOSTIC_9F0A",
		}},
	})
	request := httptest.NewRequest(http.MethodGet, "/api/v1/metrics", nil)
	response := httptest.NewRecorder()
	NewRouter(store).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	body := response.Body.String()
	if strings.Contains(body, "SECRET_DIAGNOSTIC_9F0A") {
		t.Errorf("API exposed provider diagnostic text: %s", body)
	}
	if !strings.Contains(body, "Disk measurements are partially unavailable.") ||
		!strings.Contains(body, "System information is partially unavailable.") {
		t.Fatalf("sanitized diagnostics should retain useful categories: %s", body)
	}

	// API sanitization must not modify the immutable snapshot retained by the store.
	original, ok := store.Load()
	if !ok || original.Disk.Warnings[0].Message != "SECRET_DIAGNOSTIC_9F0A" {
		t.Fatalf("API sanitization modified the stored snapshot: %+v", original.Disk)
	}
}

func TestMetricsHandlerRejectsNonGetMethod(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/metrics", nil)
	response := httptest.NewRecorder()

	NewRouter(monitoring.NewSnapshotStore()).ServeHTTP(response, request)

	if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("unexpected method response: status=%d allow=%q", response.Code, response.Header().Get("Allow"))
	}
}
