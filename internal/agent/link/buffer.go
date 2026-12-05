package link

import (
	"slices"
	"sync"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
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

func (b *Buffer) Push(samples []*viyv1.Sample) { b.push(&viyv1.MetricBatch{Samples: samples}) }

// PushResult queues one check result in a batch of its own.
func (b *Buffer) PushResult(r *viyv1.CheckResult) {
	b.push(&viyv1.MetricBatch{Results: []*viyv1.CheckResult{r}})
}

func (b *Buffer) push(batch *viyv1.MetricBatch) {
	b.mu.Lock()
	b.seq++
	batch.Seq = b.seq
	b.batches = append(b.batches, batch)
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
