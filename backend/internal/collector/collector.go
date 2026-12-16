package collector

import (
	"context"

	"github.com/JABIR-YASSER/devpulse/backend/internal/metrics"
)

type CPUCollector interface {
	Collect(context.Context) (metrics.CPU, error)
}

type MemoryCollector interface {
	Collect(context.Context) (metrics.Memory, error)
}

type DiskCollector interface {
	Collect(context.Context) (metrics.Disk, error)
}

type NetworkCollector interface {
	Collect(context.Context) (metrics.Network, error)
}

type SystemCollector interface {
	Collect(context.Context) (metrics.System, error)
}
