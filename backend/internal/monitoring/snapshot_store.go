package monitoring

import (
	"sync"

	"github.com/JABIR-YASSER/devpulse/backend/internal/metrics"
)

// SnapshotStore retains the latest completed collection cycle. Published
// snapshots are immutable after Store; Load returns a value copy for readers.
type SnapshotStore struct {
	mu        sync.RWMutex
	snapshot  metrics.Snapshot
	available bool
}

func NewSnapshotStore() *SnapshotStore {
	return &SnapshotStore{}
}

func (s *SnapshotStore) Store(snapshot metrics.Snapshot) {
	s.mu.Lock()
	s.snapshot = snapshot
	s.available = true
	s.mu.Unlock()
}

func (s *SnapshotStore) Load() (metrics.Snapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshot, s.available
}
