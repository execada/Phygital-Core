package api

import (
	"context"
	"sync"
	"time"

	"github.com/phygitalcore/backend/internal/model"
	"golang.org/x/sync/singleflight"
)

// Cache only predefined periods. Arbitrary custom ranges cannot grow this map.
type statsCache struct {
	mu      sync.Mutex
	entries map[string]statsEntry
	group   singleflight.Group
}

type statsEntry struct {
	result  *model.Stats
	expires time.Time
}

func (s *Server) dashboardStats(ctx context.Context, period string, from, to time.Time) (*model.Stats, error) {
	load := func(ctx context.Context) (*model.Stats, error) {
		result, err := s.store.Stats(ctx, from, to, s.cfg.Location.String())
		if err != nil {
			return nil, err
		}
		result.Period = period
		return result, nil
	}
	if period == "custom" {
		return load(ctx)
	}
	cache := &s.stats
	key := period + from.String() + to.String()
	result := cache.group.DoChan(key, func() (any, error) {
		cache.mu.Lock()
		entry, ok := cache.entries[period]
		cache.mu.Unlock()
		if ok && time.Now().Before(entry.expires) && entry.result.From.Equal(from) && entry.result.To.Equal(to) {
			return entry.result, nil
		}
		// A cancelled client must not cancel the query for other waiting admins.
		shared, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		value, err := load(shared)
		if err != nil {
			return nil, err
		}
		cache.mu.Lock()
		if cache.entries == nil {
			cache.entries = make(map[string]statsEntry)
		}
		cache.entries[period] = statsEntry{value, time.Now().Add(5 * time.Second)}
		cache.mu.Unlock()
		return value, nil
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-result:
		if r.Err != nil {
			return nil, r.Err
		}
		return r.Val.(*model.Stats), nil
	}
}
