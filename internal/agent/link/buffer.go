package link

import (
	"slices"
	"sync"

	viyv1 "viy/gen/viy/v1"
)

// Buffer holds numbered batches until the aggregator acknowledges them.
// When full, the oldest batch is dropped.
type Buffer struct {
	max     int
	mu      sync.Mutex
	seq     uint64
	batches []*viyv1.MetricBatch
	pushed  chan struct{}
}

func NewBuffer(max int) *Buffer {
	return &Buffer{max: max, pushed: make(chan struct{}, 1)}
}

func (b *Buffer) Push(samples []*viyv1.Sample) {
	b.mu.Lock()
	b.seq++
	b.batches = append(b.batches, &viyv1.MetricBatch{Seq: b.seq, Samples: samples})
	if len(b.batches) > b.max {
		b.batches = b.batches[1:]
	}
	b.mu.Unlock()
	select {
	case b.pushed <- struct{}{}:
	default:
	}
}

// After returns the held batches with a sequence number above seq.
func (b *Buffer) After(seq uint64) []*viyv1.MetricBatch {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.batches[b.above(seq):])
}

// Ack forgets all batches up to and including seq.
func (b *Buffer) Ack(seq uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.batches = b.batches[b.above(seq):]
}

func (b *Buffer) above(seq uint64) int {
	i := 0
	for i < len(b.batches) && b.batches[i].Seq <= seq {
		i++
	}
	return i
}
