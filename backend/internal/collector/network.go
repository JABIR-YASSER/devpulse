package collector

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	gopsnet "github.com/shirou/gopsutil/v4/net"

	"github.com/JABIR-YASSER/devpulse/backend/internal/metrics"
)

type networkProvider interface {
	IOCountersWithContext(context.Context, bool) ([]gopsnet.IOCountersStat, error)
	InterfacesWithContext(context.Context) ([]gopsnet.InterfaceStat, error)
}

type gopsutilNetworkProvider struct{}

func (gopsutilNetworkProvider) IOCountersWithContext(ctx context.Context, perNIC bool) ([]gopsnet.IOCountersStat, error) {
	return gopsnet.IOCountersWithContext(ctx, perNIC)
}

func (gopsutilNetworkProvider) InterfacesWithContext(ctx context.Context) ([]gopsnet.InterfaceStat, error) {
	return gopsnet.InterfacesWithContext(ctx)
}

type Network struct {
	collectGate chan struct{}
	provider    networkProvider
	now         func() time.Time
	baseline    map[string]networkBaseline
}

func NewNetwork() *Network {
	return &Network{
		collectGate: make(chan struct{}, 1),
		provider:    gopsutilNetworkProvider{},
		now:         time.Now,
		baseline:    make(map[string]networkBaseline),
	}
}

func newNetwork(provider networkProvider) (*Network, error) {
	if provider == nil {
		return nil, errors.New("network collector provider is nil")
	}
	return &Network{
		collectGate: make(chan struct{}, 1),
		provider:    provider,
		now:         time.Now,
		baseline:    make(map[string]networkBaseline),
	}, nil
}

type networkObservation struct {
	id              string
	name            string
	index           metrics.Measurement[int]
	status          metrics.Measurement[string]
	statusKnown     bool
	up              bool
	bytesReceived   uint64
	bytesSent       uint64
	packetsReceived uint64
	packetsSent     uint64
}

type networkBaseline struct {
	observedAt    time.Time
	bytesReceived uint64
	bytesSent     uint64
}

func networkID(index int, indexAvailable bool, name string) string {
	if indexAvailable && index > 0 {
		return "index:" + strconv.Itoa(index)
	}
	if name != "" {
		return "name:" + name
	}
	return ""
}

func (c *Network) Collect(ctx context.Context) (metrics.Network, error) {
	if err := ctx.Err(); err != nil {
		return metrics.Network{}, fmt.Errorf("network collect: %w", err)
	}
	select {
	case c.collectGate <- struct{}{}:
		defer func() { <-c.collectGate }()
	case <-ctx.Done():
		return metrics.Network{}, fmt.Errorf("network collect: %w", ctx.Err())
	}
	if err := ctx.Err(); err != nil {
		return metrics.Network{}, fmt.Errorf("network collect: %w", err)
	}

	interfaces, interfaceErr := c.provider.InterfacesWithContext(ctx)
	if err := ctx.Err(); err != nil {
		return metrics.Network{}, fmt.Errorf("network enumerate interfaces: %w", err)
	}
	counters, counterErr := c.provider.IOCountersWithContext(ctx, true)
	if err := ctx.Err(); err != nil {
		return metrics.Network{}, fmt.Errorf("network read counters: %w", err)
	}
	if counterErr != nil {
		return metrics.Network{}, fmt.Errorf("network read interface counters: %w", counterErr)
	}

	interfaceByName := make(map[string]gopsnet.InterfaceStat, len(interfaces))
	for _, networkInterface := range interfaces {
		interfaceByName[networkInterface.Name] = networkInterface
	}

	observations := make([]networkObservation, 0, len(counters))
	for _, counter := range counters {
		observed := networkObservation{
			name: counter.Name, bytesReceived: counter.BytesRecv, bytesSent: counter.BytesSent,
			packetsReceived: counter.PacketsRecv, packetsSent: counter.PacketsSent,
			index:  metrics.Unavailable[int]("interface index is unavailable"),
			status: metrics.Unavailable[string]("interface status is unavailable"),
		}
		if networkInterface, ok := interfaceByName[counter.Name]; ok {
			observed.id = networkID(networkInterface.Index, networkInterface.Index > 0, counter.Name)
			if networkInterface.Index > 0 {
				observed.index = metrics.Available(networkInterface.Index)
			}
			if len(networkInterface.Flags) > 0 {
				observed.statusKnown = true
				observed.up = containsFlag(networkInterface.Flags, "up")
				status := "down"
				if observed.up {
					status = "up"
				}
				observed.status = metrics.Available(status)
			}
		} else {
			observed.id = networkID(0, false, counter.Name)
		}
		if observed.id == "" {
			return metrics.Network{}, errors.New("network provider returned an interface without a stable index or name")
		}
		observations = append(observations, observed)
	}

	timestamp := c.now().UTC()
	result := metrics.Network{Timestamp: timestamp}
	if interfaceErr != nil {
		result.Warnings = append(result.Warnings, metrics.CollectionError{
			Collector: "network", Operation: "enumerate interface metadata", Recoverable: true, Message: interfaceErr.Error(),
		})
	}
	result.Interfaces, c.baseline, counterErr = calculateNetworkRates(observations, timestamp, c.baseline)
	if counterErr != nil {
		return metrics.Network{}, counterErr
	}
	return result, nil
}

func containsFlag(flags []string, wanted string) bool {
	for _, flag := range flags {
		if strings.EqualFold(flag, wanted) {
			return true
		}
	}
	return false
}

func calculateNetworkRates(observations []networkObservation, observedAt time.Time, previous map[string]networkBaseline) ([]metrics.NetworkInterface, map[string]networkBaseline, error) {
	ordered := append([]networkObservation(nil), observations...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].id < ordered[j].id })

	results := make([]metrics.NetworkInterface, 0, len(ordered))
	next := make(map[string]networkBaseline, len(ordered))
	seen := make(map[string]struct{}, len(ordered))
	for _, current := range ordered {
		if current.id == "" {
			return nil, nil, errors.New("network observation has no stable identity")
		}
		if _, exists := seen[current.id]; exists {
			return nil, nil, fmt.Errorf("duplicate network interface identity %q", current.id)
		}
		seen[current.id] = struct{}{}

		output := metrics.NetworkInterface{
			ID: current.id, Name: current.name, Index: current.index, Status: current.status,
			BytesReceived: current.bytesReceived, BytesSent: current.bytesSent,
			PacketsReceived: current.packetsReceived, PacketsSent: current.packetsSent,
			DownloadBytesPerSecond: metrics.Unavailable[float64]("initializing interface baseline"),
			UploadBytesPerSecond:   metrics.Unavailable[float64]("initializing interface baseline"),
		}
		if current.statusKnown && !current.up {
			output.DownloadBytesPerSecond = metrics.Unavailable[float64]("interface is down")
			output.UploadBytesPerSecond = metrics.Unavailable[float64]("interface is down")
		} else if baseline, exists := previous[current.id]; exists {
			elapsed := observedAt.Sub(baseline.observedAt).Seconds()
			if elapsed <= 0 {
				output.DownloadBytesPerSecond = metrics.Unavailable[float64]("elapsed time must be positive")
				output.UploadBytesPerSecond = metrics.Unavailable[float64]("elapsed time must be positive")
			} else if current.bytesReceived < baseline.bytesReceived || current.bytesSent < baseline.bytesSent {
				output.DownloadBytesPerSecond = metrics.Unavailable[float64]("interface counters reset; baseline re-established")
				output.UploadBytesPerSecond = metrics.Unavailable[float64]("interface counters reset; baseline re-established")
			} else {
				download := float64(current.bytesReceived-baseline.bytesReceived) / elapsed
				upload := float64(current.bytesSent-baseline.bytesSent) / elapsed
				if math.IsNaN(download) || math.IsInf(download, 0) || math.IsNaN(upload) || math.IsInf(upload, 0) {
					output.DownloadBytesPerSecond = metrics.Unavailable[float64]("throughput is outside representable range")
					output.UploadBytesPerSecond = metrics.Unavailable[float64]("throughput is outside representable range")
				} else {
					output.DownloadBytesPerSecond = metrics.Available(download)
					output.UploadBytesPerSecond = metrics.Available(upload)
				}
			}
		}

		if !current.statusKnown || current.up {
			updated := networkBaseline{
				observedAt: observedAt, bytesReceived: current.bytesReceived, bytesSent: current.bytesSent,
			}
			if previousBaseline, exists := previous[current.id]; exists && !observedAt.After(previousBaseline.observedAt) {
				updated = previousBaseline
			}
			next[current.id] = updated
		}
		results = append(results, output)
	}
	return results, next, nil
}
