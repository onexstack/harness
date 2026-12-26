package asyncstore

import (
	"context"
	"fmt"
	"time"

	retryutil "github.com/onexstack/onexstack/pkg/util/retry"
)

// Factory defines the interface for accessing asynchronous data stores.
// It acts as a gateway to various specific read-only snapshots.
type Factory interface {
	Fake() *FakeStore
}

// store is the concrete implementation of the Factory interface.
type store struct {
	fakeStore *FakeStore
}

// NewStore initializes the store factory and starts the background sync loop.
// The first sync runs synchronously; if it fails, the error is returned so the
// caller (and Wire) can fail fast instead of serving empty data.
func NewStore(ctx context.Context, interval time.Duration) (Factory, error) {
	fs := NewFakeStore()

	if err := retryutil.RunImmediatelyThenPeriod(ctx, fs.Sync, interval); err != nil {
		return nil, fmt.Errorf("start async store background sync: %w", err)
	}

	return &store{fakeStore: fs}, nil
}

// Fake returns the underlying FakeStore instance.
func (s *store) Fake() *FakeStore {
	return s.fakeStore
}
