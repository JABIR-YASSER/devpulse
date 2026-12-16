//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/JABIR-YASSER/devpulse/backend/internal/api"
	"github.com/JABIR-YASSER/devpulse/backend/internal/metrics"
	"github.com/JABIR-YASSER/devpulse/backend/internal/monitoring"
)

func TestRealHostMetrics(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	service, err := monitoring.NewDefault()
	if err != nil {
		t.Fatal(err)
	}

	first := service.CollectOnce(ctx)
	if first.CPU == nil || first.Memory == nil || first.Disk == nil || first.Network == nil || first.System == nil {
		t.Fatalf("expected independent host collectors to return results; failed collectors=%v", first.Errors)
	}
	if !first.CPU.TotalUsagePercent.Available || first.CPU.TotalUsagePercent.Value == nil ||
		*first.CPU.TotalUsagePercent.Value < 0 || *first.CPU.TotalUsagePercent.Value > 100 {
		t.Fatalf("real CPU utilization was unavailable or invalid")
	}
	if first.CPU.PerCoreUsagePercent.Value == nil || len(*first.CPU.PerCoreUsagePercent.Value) == 0 {
		t.Fatal("real per-core CPU utilization was unavailable")
	}
	if first.Memory.TotalBytes == 0 || first.Memory.UsedBytes > first.Memory.TotalBytes ||
		first.Memory.AvailableBytes > first.Memory.TotalBytes || !first.Memory.UsagePercent.Available {
		t.Fatal("real memory values were unavailable or inconsistent")
	}
	availablePartitions := 0
	for _, partition := range first.Disk.Partitions {
		if partition.Capacity.Available && partition.Capacity.Value != nil {
			availablePartitions++
		}
	}
	if len(first.Disk.Partitions) > 0 && availablePartitions == 0 {
		t.Fatal("disk partitions were detected but no capacity reading was available")
	}
	if !first.System.OperatingSystem.Available || !first.System.Architecture.Available {
		t.Fatal("real system identity fields were unavailable")
	}
	latest := monitoring.NewSnapshotStore()
	latest.Store(first)
	apiRequest := httptest.NewRequest(http.MethodGet, "/api/v1/metrics", nil)
	apiRequest.RemoteAddr = "127.0.0.1:54321"
	apiRequest.Host = "127.0.0.1:8080"
	apiResponse := httptest.NewRecorder()
	api.NewRouter(latest).ServeHTTP(apiResponse, apiRequest)
	if apiResponse.Code != http.StatusOK {
		t.Fatalf("metrics API returned status %d: %s", apiResponse.Code, apiResponse.Body.String())
	}
	var exposed metrics.Snapshot
	if err := json.NewDecoder(apiResponse.Body).Decode(&exposed); err != nil {
		t.Fatalf("decode real metrics API snapshot: %v", err)
	}
	if exposed.CPU == nil || exposed.Memory == nil || exposed.Disk == nil || exposed.Network == nil || exposed.System == nil {
		t.Fatalf("metrics API omitted a real collector result: %s", apiResponse.Body.String())
	}
	if exposed.System.Hostname.Available || exposed.System.Hostname.Value != nil {
		t.Fatal("metrics API exposed the collected hostname")
	}
	for _, iface := range first.Network.Interfaces {
		if iface.DownloadBytesPerSecond.Available || iface.UploadBytesPerSecond.Available {
			t.Fatalf("first network observation must establish a baseline for %q", iface.ID)
		}
	}

	second := service.CollectOnce(ctx)
	if second.Network == nil {
		t.Fatal("network collector failed on its second observation")
	}
	for _, iface := range second.Network.Interfaces {
		for _, rate := range []metrics.Measurement[float64]{iface.DownloadBytesPerSecond, iface.UploadBytesPerSecond} {
			if rate.Available && (rate.Value == nil || *rate.Value < 0) {
				t.Fatalf("network collector returned invalid throughput for interface %q", iface.ID)
			}
		}
	}
	t.Logf("real host snapshot verified: CPU, memory, disk partitions=%d, network interfaces=%d; identifiers and raw values omitted",
		len(first.Disk.Partitions), len(second.Network.Interfaces))
}
