package collector

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/JABIR-YASSER/devpulse/backend/internal/metrics"
	gopsnet "github.com/shirou/gopsutil/v4/net"
)

type fakeNetworkProvider struct {
	interfaces   []gopsnet.InterfaceStat
	interfaceErr error
	counters     []gopsnet.IOCountersStat
	counterErr   error
}

func (p fakeNetworkProvider) IOCountersWithContext(context.Context, bool) ([]gopsnet.IOCountersStat, error) {
	return p.counters, p.counterErr
}

func (p fakeNetworkProvider) InterfacesWithContext(context.Context) ([]gopsnet.InterfaceStat, error) {
	return p.interfaces, p.interfaceErr
}

func observation(id, name string, index int, received, sent uint64, status string) networkObservation {
	item := networkObservation{
		id: id, name: name, index: metrics.Unavailable[int]("no index"),
		status:        metrics.Unavailable[string]("no status"),
		bytesReceived: received, bytesSent: sent,
	}
	if index > 0 {
		item.index = metrics.Available(index)
	}
	if status != "" {
		item.statusKnown = true
		item.up = status == "up"
		item.status = metrics.Available(status)
	}
	return item
}

func TestNetworkFirstObservationIsUnavailableThenUsesActualElapsedTime(t *testing.T) {
	start := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	observations := []networkObservation{observation("index:4", "Ethernet", 4, 1000, 500, "up")}

	first, baseline, err := calculateNetworkRates(observations, start, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first[0].DownloadBytesPerSecond.Available || first[0].UploadBytesPerSecond.Available {
		t.Fatal("first throughput observation must be unavailable")
	}

	secondAt := start.Add(2500 * time.Millisecond)
	second, _, err := calculateNetworkRates(
		[]networkObservation{observation("index:4", "Ethernet", 4, 3500, 1500, "up")},
		secondAt, baseline,
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := *second[0].DownloadBytesPerSecond.Value; got != 1000 {
		t.Fatalf("download rate = %v, want 1000 bytes/second", got)
	}
	if got := *second[0].UploadBytesPerSecond.Value; got != 400 {
		t.Fatalf("upload rate = %v, want 400 bytes/second", got)
	}
}

func TestNetworkStaleObservationKeepsNewerBaseline(t *testing.T) {
	start := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	newerBaseline := map[string]networkBaseline{
		"index:4": {observedAt: start.Add(2 * time.Second), bytesReceived: 300, bytesSent: 150},
	}

	stale, afterStale, err := calculateNetworkRates([]networkObservation{
		observation("index:4", "Ethernet", 4, 100, 50, "up"),
	}, start.Add(time.Second), newerBaseline)
	if err != nil {
		t.Fatal(err)
	}
	if stale[0].DownloadBytesPerSecond.Available || stale[0].UploadBytesPerSecond.Available {
		t.Fatal("stale observations must not produce throughput")
	}
	if got := afterStale["index:4"]; got != newerBaseline["index:4"] {
		t.Fatalf("stale observation replaced the newer baseline: got %+v, want %+v", got, newerBaseline["index:4"])
	}

	next, _, err := calculateNetworkRates([]networkObservation{
		observation("index:4", "Ethernet", 4, 400, 200, "up"),
	}, start.Add(3*time.Second), afterStale)
	if err != nil {
		t.Fatal(err)
	}
	if got := *next[0].DownloadBytesPerSecond.Value; got != 100 {
		t.Fatalf("download rate after stale observation = %v, want 100 bytes/second", got)
	}
	if got := *next[0].UploadBytesPerSecond.Value; got != 50 {
		t.Fatalf("upload rate after stale observation = %v, want 50 bytes/second", got)
	}
}

type networkCallIDKey struct{}

type overlappingNetworkProvider struct {
	firstStarted  chan struct{}
	releaseFirst  chan struct{}
	secondStarted chan struct{}
	mu            sync.Mutex
	lastCallID    string
}

func (p *overlappingNetworkProvider) InterfacesWithContext(ctx context.Context) ([]gopsnet.InterfaceStat, error) {
	callID, _ := ctx.Value(networkCallIDKey{}).(string)
	switch callID {
	case "first":
		close(p.firstStarted)
		select {
		case <-p.releaseFirst:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	case "second":
		select {
		case <-p.secondStarted:
		default:
			close(p.secondStarted)
		}
	}
	return []gopsnet.InterfaceStat{{Name: "Ethernet", Index: 4, Flags: []string{"up"}}}, nil
}

func (p *overlappingNetworkProvider) IOCountersWithContext(ctx context.Context, _ bool) ([]gopsnet.IOCountersStat, error) {
	callID, _ := ctx.Value(networkCallIDKey{}).(string)
	p.mu.Lock()
	p.lastCallID = callID
	p.mu.Unlock()

	counters := map[string]uint64{"first": 100, "second": 500, "third": 600}
	return []gopsnet.IOCountersStat{{Name: "Ethernet", BytesRecv: counters[callID], BytesSent: counters[callID]}}, nil
}

func TestNetworkConcurrentCollectsAreSerializedThroughBaselineCommit(t *testing.T) {
	provider := &overlappingNetworkProvider{
		firstStarted:  make(chan struct{}),
		releaseFirst:  make(chan struct{}),
		secondStarted: make(chan struct{}),
	}
	collector, err := newNetwork(provider)
	if err != nil {
		t.Fatal(err)
	}
	baseTime := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	collector.now = func() time.Time {
		provider.mu.Lock()
		callID := provider.lastCallID
		provider.mu.Unlock()
		switch callID {
		case "first":
			return baseTime
		case "second":
			return baseTime.Add(time.Second)
		default:
			return baseTime.Add(2 * time.Second)
		}
	}

	type collectResult struct {
		value metrics.Network
		err   error
	}
	firstDone := make(chan collectResult, 1)
	secondDone := make(chan collectResult, 1)
	firstCtx := context.WithValue(context.Background(), networkCallIDKey{}, "first")
	secondCtx := context.WithValue(context.Background(), networkCallIDKey{}, "second")
	go func() {
		value, collectErr := collector.Collect(firstCtx)
		firstDone <- collectResult{value: value, err: collectErr}
	}()
	select {
	case <-provider.firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("first network collection did not reach the provider")
	}

	secondCallStarted := make(chan struct{})
	go func() {
		close(secondCallStarted)
		value, collectErr := collector.Collect(secondCtx)
		secondDone <- collectResult{value: value, err: collectErr}
	}()
	<-secondCallStarted
	select {
	case <-provider.secondStarted:
		close(provider.releaseFirst)
		<-firstDone
		<-secondDone
		t.Fatal("second network collection reached the provider before the first baseline commit")
	case <-time.After(100 * time.Millisecond):
	}
	close(provider.releaseFirst)

	first := <-firstDone
	second := <-secondDone
	if first.err != nil || second.err != nil {
		t.Fatalf("overlapping collections failed: first=%v second=%v", first.err, second.err)
	}

	thirdCtx := context.WithValue(context.Background(), networkCallIDKey{}, "third")
	third, err := collector.Collect(thirdCtx)
	if err != nil {
		t.Fatal(err)
	}
	if got := *third.Interfaces[0].DownloadBytesPerSecond.Value; got != 100 {
		t.Fatalf("rate after serialized collections = %v, want 100 bytes/second", got)
	}
}

func TestNetworkCounterResetReestablishesBaseline(t *testing.T) {
	start := time.Now().UTC()
	initial, baseline, err := calculateNetworkRates([]networkObservation{
		observation("index:7", "Wi-Fi", 7, 800, 400, "up"),
	}, start, nil)
	if err != nil || initial[0].DownloadBytesPerSecond.Available {
		t.Fatalf("initial baseline = %+v, err=%v", initial, err)
	}

	resetAt := start.Add(time.Second)
	reset, baseline, err := calculateNetworkRates([]networkObservation{
		observation("index:7", "Wi-Fi", 7, 10, 5, "up"),
	}, resetAt, baseline)
	if err != nil {
		t.Fatal(err)
	}
	if reset[0].DownloadBytesPerSecond.Available {
		t.Fatal("counter reset must not produce a negative or fabricated speed")
	}

	next, _, err := calculateNetworkRates([]networkObservation{
		observation("index:7", "Wi-Fi", 7, 110, 25, "up"),
	}, resetAt.Add(2*time.Second), baseline)
	if err != nil {
		t.Fatal(err)
	}
	if got := *next[0].DownloadBytesPerSecond.Value; got != 50 {
		t.Fatalf("rate after reset = %v, want 50 bytes/second", got)
	}
}

func TestNetworkDisappearanceAndReconnectionStartsNewBaseline(t *testing.T) {
	start := time.Now().UTC()
	_, baseline, err := calculateNetworkRates([]networkObservation{
		observation("index:2", "Ethernet", 2, 100, 100, "up"),
	}, start, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, baseline, err = calculateNetworkRates(nil, start.Add(time.Second), baseline)
	if err != nil {
		t.Fatal(err)
	}
	reconnected, _, err := calculateNetworkRates([]networkObservation{
		observation("index:2", "Ethernet", 2, 200, 200, "up"),
	}, start.Add(2*time.Second), baseline)
	if err != nil {
		t.Fatal(err)
	}
	if reconnected[0].DownloadBytesPerSecond.Available {
		t.Fatal("reconnected interface must begin with a fresh baseline")
	}
}

func TestNetworkInterfaceRenameRetainsStableIndexAndMultipleInterfaces(t *testing.T) {
	start := time.Now().UTC()
	_, baseline, err := calculateNetworkRates([]networkObservation{
		observation("index:2", "Ethernet", 2, 100, 50, "up"),
		observation("index:8", "Wi-Fi", 8, 500, 500, "up"),
	}, start, nil)
	if err != nil {
		t.Fatal(err)
	}
	next, _, err := calculateNetworkRates([]networkObservation{
		observation("index:2", "Wired network", 2, 300, 100, "up"),
		observation("index:8", "Wi-Fi", 8, 900, 600, "up"),
	}, start.Add(2*time.Second), baseline)
	if err != nil {
		t.Fatal(err)
	}
	if len(next) != 2 || next[0].Name != "Wired network" || next[0].ID != "index:2" {
		t.Fatalf("interface identity did not survive rename: %+v", next)
	}
	if *next[0].DownloadBytesPerSecond.Value != 100 || *next[1].DownloadBytesPerSecond.Value != 200 {
		t.Fatalf("unexpected per-interface rates: %+v", next)
	}
}

func TestNetworkDownInterfaceClearsBaselineAndZeroElapsedIsUnavailable(t *testing.T) {
	start := time.Now().UTC()
	_, baseline, err := calculateNetworkRates([]networkObservation{
		observation("index:3", "Ethernet", 3, 100, 100, "up"),
	}, start, nil)
	if err != nil {
		t.Fatal(err)
	}
	down, baseline, err := calculateNetworkRates([]networkObservation{
		observation("index:3", "Ethernet", 3, 200, 200, "down"),
	}, start.Add(time.Second), baseline)
	if err != nil {
		t.Fatal(err)
	}
	if down[0].DownloadBytesPerSecond.Available || len(baseline) != 0 {
		t.Fatal("down interface must not retain a throughput baseline")
	}
	up, baseline, err := calculateNetworkRates([]networkObservation{
		observation("index:3", "Ethernet", 3, 200, 200, "up"),
	}, start.Add(2*time.Second), baseline)
	if err != nil || up[0].DownloadBytesPerSecond.Available {
		t.Fatalf("interface reconnection must initialize: %+v, err=%v", up, err)
	}
	zeroElapsed, _, err := calculateNetworkRates([]networkObservation{
		observation("index:3", "Ethernet", 3, 300, 300, "up"),
	}, start.Add(2*time.Second), baseline)
	if err != nil {
		t.Fatal(err)
	}
	if zeroElapsed[0].DownloadBytesPerSecond.Available {
		t.Fatal("zero elapsed time must be unavailable")
	}
}

func TestNetworkUsesNameWhenIndexIsUnavailable(t *testing.T) {
	if got := networkID(0, false, "Loopback"); got != "name:Loopback" {
		t.Fatalf("fallback identity = %q", got)
	}
	if got := networkID(3, true, "Ethernet"); got != "index:3" {
		t.Fatalf("stable identity = %q", got)
	}
}

func TestNetworkCollectorKeepsCountersWhenInterfaceMetadataFails(t *testing.T) {
	provider := fakeNetworkProvider{
		interfaceErr: errors.New("metadata unavailable"),
		counters:     []gopsnet.IOCountersStat{{Name: "Loopback", BytesRecv: 123, BytesSent: 45}},
	}
	collector, err := newNetwork(provider)
	if err != nil {
		t.Fatal(err)
	}
	got, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Interfaces) != 1 || got.Interfaces[0].BytesReceived != 123 {
		t.Fatalf("expected available counters despite metadata error: %+v", got)
	}
	if len(got.Warnings) != 1 || got.Interfaces[0].Index.Available {
		t.Fatalf("expected warning and unavailable index: %+v", got)
	}
}
