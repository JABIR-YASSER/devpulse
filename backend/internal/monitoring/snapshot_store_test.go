package monitoring

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JABIR-YASSER/devpulse/backend/internal/metrics"
)

func TestSnapshotStoreReportsReadinessAndLatestValue(t *testing.T) {
	store := NewSnapshotStore()
	if _, ok := store.Load(); ok {
		t.Fatal("new snapshot store must not report a snapshot before the first collection")
	}

	store.Store(metrics.Snapshot{Timestamp: time.Unix(5, 0).UTC()})
	got, ok := store.Load()
	if !ok || !got.Timestamp.Equal(time.Unix(5, 0).UTC()) {
		t.Fatalf("snapshot store returned (%+v, %t), want latest timestamp", got, ok)
	}
}

func TestSnapshotStoreSupportsConcurrentReadersAndWriters(t *testing.T) {
	store := NewSnapshotStore()
	const readerCount = 8
	const writeCount = 100
	start := make(chan struct{})
	stop := make(chan struct{})
	readersActive := make(chan int, readerCount)
	type readAck struct {
		reader int
		round  int64
	}
	readAcks := make(chan readAck, readerCount*writeCount)
	var currentRound atomic.Int64
	var totalReads atomic.Uint64
	readsByReader := make([]atomic.Uint64, readerCount)
	roundsByReader := make([]atomic.Uint64, readerCount)
	var readers sync.WaitGroup
	for reader := range readerCount {
		readers.Add(1)
		go func(reader int) {
			defer readers.Done()
			<-start
			_, ok := store.Load()
			totalReads.Add(1)
			readsByReader[reader].Add(1)
			if ok {
				t.Errorf("new store unexpectedly contained a snapshot")
			}
			readersActive <- reader
			lastAcknowledgedRound := int64(0)
			for {
				select {
				case <-stop:
					return
				default:
				}
				snapshot, ok := store.Load()
				totalReads.Add(1)
				readsByReader[reader].Add(1)
				if ok && (snapshot.CPU == nil || snapshot.CPU.TotalUsagePercent.Value == nil) {
					t.Errorf("published snapshot was incomplete: %+v", snapshot)
					return
				}
				round := currentRound.Load()
				if ok && round > lastAcknowledgedRound && snapshot.Timestamp.Unix() == round {
					select {
					case readAcks <- readAck{reader: reader, round: round}:
						lastAcknowledgedRound = round
					case <-stop:
						return
					}
				}
			}
		}(reader)
	}
	close(start)
	for range readerCount {
		select {
		case <-readersActive:
		case <-time.After(2 * time.Second):
			close(stop)
			readers.Wait()
			t.Fatal("not all readers became active before writes began")
		}
	}
	for round := int64(1); round <= writeCount; round++ {
		usage := float64(round % 101)
		store.Store(metrics.Snapshot{
			Timestamp: time.Unix(round, 0).UTC(),
			CPU:       &metrics.CPU{TotalUsagePercent: metrics.Available(usage)},
		})
		currentRound.Store(round)

		readersSeen := make([]bool, readerCount)
		remaining := readerCount
		timer := time.NewTimer(2 * time.Second)
		for remaining > 0 {
			select {
			case ack := <-readAcks:
				if ack.round == round && !readersSeen[ack.reader] {
					readersSeen[ack.reader] = true
					roundsByReader[ack.reader].Add(1)
					remaining--
				}
			case <-timer.C:
				close(stop)
				readers.Wait()
				t.Fatalf("only %d of %d readers loaded snapshot version %d during the write phase", readerCount-remaining, readerCount, round)
			}
		}
		timer.Stop()
	}
	close(stop)
	readers.Wait()
	for reader := range readerCount {
		if got := roundsByReader[reader].Load(); got != writeCount {
			t.Errorf("reader %d observed %d write rounds, want %d", reader, got, writeCount)
		}
		if got := readsByReader[reader].Load(); got < uint64(writeCount+1) {
			t.Errorf("reader %d performed %d reads, want at least %d", reader, got, writeCount+1)
		}
	}
	if got := totalReads.Load(); got < uint64(readerCount*(writeCount+1)) {
		t.Fatalf("total reads = %d, want at least %d", got, readerCount*(writeCount+1))
	}
}
