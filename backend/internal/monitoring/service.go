package monitoring

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/JABIR-YASSER/devpulse/backend/internal/collector"
	"github.com/JABIR-YASSER/devpulse/backend/internal/metrics"
)

const DefaultInterval = time.Second

type Dependencies struct {
	CPU     collector.CPUCollector
	Memory  collector.MemoryCollector
	Disk    collector.DiskCollector
	Network collector.NetworkCollector
	System  collector.SystemCollector
}

type Service struct {
	interval   time.Duration
	collectors Dependencies
	logger     *slog.Logger
	now        func() time.Time
}

func New(interval time.Duration, dependencies Dependencies, logger *slog.Logger) (*Service, error) {
	if interval <= 0 {
		return nil, fmt.Errorf("monitoring interval must be positive: %s", interval)
	}
	if dependencies.CPU == nil || dependencies.Memory == nil || dependencies.Disk == nil || dependencies.Network == nil || dependencies.System == nil {
		return nil, errors.New("all monitoring collectors must be configured")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{interval: interval, collectors: dependencies, logger: logger, now: time.Now}, nil
}

func NewDefault() (*Service, error) {
	return NewDefaultWithInterval(DefaultInterval)
}

func NewDefaultWithInterval(interval time.Duration) (*Service, error) {
	cpuCollector, err := collector.NewCPU(interval)
	if err != nil {
		return nil, err
	}
	return New(interval, Dependencies{
		CPU: cpuCollector, Memory: collector.NewMemory(), Disk: collector.NewDisk(),
		Network: collector.NewNetwork(), System: collector.NewSystem(),
	}, nil)
}

type collectionResult struct {
	name  string
	apply func(*metrics.Snapshot)
	err   error
}

func (s *Service) CollectOnce(ctx context.Context) metrics.Snapshot {
	snapshot := metrics.Snapshot{Timestamp: s.now().UTC()}
	if ctx == nil {
		snapshot.Errors = []metrics.CollectionError{{
			Collector: "monitoring", Operation: "collect", Recoverable: false, Message: "context is nil",
		}}
		return snapshot
	}

	tasks := []func(context.Context) collectionResult{
		func(ctx context.Context) collectionResult {
			value, err := s.collectors.CPU.Collect(ctx)
			return collectionResult{name: "cpu", apply: func(out *metrics.Snapshot) { out.CPU = &value }, err: err}
		},
		func(ctx context.Context) collectionResult {
			value, err := s.collectors.Memory.Collect(ctx)
			return collectionResult{name: "memory", apply: func(out *metrics.Snapshot) { out.Memory = &value }, err: err}
		},
		func(ctx context.Context) collectionResult {
			value, err := s.collectors.Disk.Collect(ctx)
			return collectionResult{name: "disk", apply: func(out *metrics.Snapshot) { out.Disk = &value }, err: err}
		},
		func(ctx context.Context) collectionResult {
			value, err := s.collectors.Network.Collect(ctx)
			return collectionResult{name: "network", apply: func(out *metrics.Snapshot) { out.Network = &value }, err: err}
		},
		func(ctx context.Context) collectionResult {
			value, err := s.collectors.System.Collect(ctx)
			return collectionResult{name: "system", apply: func(out *metrics.Snapshot) { out.System = &value }, err: err}
		},
	}

	results := make(chan collectionResult, len(tasks))
	for _, task := range tasks {
		task := task
		go func() {
			results <- task(ctx)
		}()
	}

	for range tasks {
		result := <-results
		if result.err != nil {
			snapshot.Errors = append(snapshot.Errors, metrics.CollectionError{
				Collector: result.name, Operation: "collect", Recoverable: true, Message: result.err.Error(),
			})
			s.logger.Warn("system metric collection failed", "collector", result.name, "error", result.err)
			continue
		}
		result.apply(&snapshot)
	}
	sort.Slice(snapshot.Errors, func(i, j int) bool {
		if snapshot.Errors[i].Collector == snapshot.Errors[j].Collector {
			return snapshot.Errors[i].Operation < snapshot.Errors[j].Operation
		}
		return snapshot.Errors[i].Collector < snapshot.Errors[j].Collector
	})
	return snapshot
}

// Run collects immediately, then waits for each interval before starting another
// cycle. A fixed set of collectors runs concurrently; cycles never overlap.
func (s *Service) Run(ctx context.Context, output chan<- metrics.Snapshot) error {
	if ctx == nil {
		return errors.New("monitoring context is nil")
	}
	if output == nil {
		return errors.New("monitoring output channel is nil")
	}
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		snapshot := s.CollectOnce(ctx)
		select {
		case output <- snapshot:
		case <-ctx.Done():
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
