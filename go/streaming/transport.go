package streaming

import (
	"context"
	"sync"
)

// InMemoryTransport implements DeltaTransport[T] over a buffered Go channel for
// single-machine multi-core streaming and deterministic testing.
type InMemoryTransport[T comparable] struct {
	mu     sync.RWMutex
	ch     chan SubdomainDelta[T]
	closed bool
}

// NewInMemoryTransport constructs an in-process DeltaTransport[T] with the given
// channel buffer size (defaults to 64 when bufferSize <= 0).
func NewInMemoryTransport[T comparable](bufferSize int) *InMemoryTransport[T] {
	if bufferSize <= 0 {
		bufferSize = 64
	}
	return &InMemoryTransport[T]{
		ch: make(chan SubdomainDelta[T], bufferSize),
	}
}

// Publish sends a defensive copy of delta onto the in-process channel.
func (t *InMemoryTransport[T]) Publish(ctx context.Context, delta SubdomainDelta[T]) error {
	if ctx == nil {
		return fmtInvalidContext()
	}
	t.mu.RLock()
	if t.closed {
		t.mu.RUnlock()
		return ErrTransportClosed
	}
	copied := SubdomainDelta[T]{
		SubdomainID:          delta.SubdomainID,
		Sequence:             delta.Sequence,
		BoundaryContribution: cloneMatrix(delta.BoundaryContribution),
		ContributionDelta:    cloneMatrix(delta.ContributionDelta),
		EliminationPasses:    delta.EliminationPasses,
	}
	select {
	case t.ch <- copied:
		t.mu.RUnlock()
		return nil
	case <-ctx.Done():
		t.mu.RUnlock()
		return ctx.Err()
	}
}

// Subscribe returns the receive channel of live SubdomainDelta[T] updates.
func (t *InMemoryTransport[T]) Subscribe(ctx context.Context) (<-chan SubdomainDelta[T], error) {
	if ctx == nil {
		return nil, fmtInvalidContext()
	}
	return t.ch, nil
}

// Close closes the underlying channel idempotently.
func (t *InMemoryTransport[T]) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.closed {
		t.closed = true
		close(t.ch)
	}
	return nil
}

func fmtInvalidContext() error {
	return ErrInvalidConfig
}
