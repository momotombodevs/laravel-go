package clockwork

import (
	"context"
	"sync"
	"time"
)

type collectorKey struct{}

// collector gathers one request's queries and log entries. A request may
// query and log from several goroutines, so every method locks.
type collector struct {
	started    time.Time
	clock      time.Time
	maxEntries int

	mu       sync.Mutex
	finished bool
	queries  []query
	log      []logEntry
}

func newCollector(started time.Time, maxEntries int) *collector {
	return &collector{started: started, clock: time.Now(), maxEntries: maxEntries}
}

func collectorFrom(ctx context.Context) *collector {
	c, _ := ctx.Value(collectorKey{}).(*collector)

	return c
}

func (c *collector) context(ctx context.Context) context.Context {
	return context.WithValue(ctx, collectorKey{}, c)
}

// now reads the wall clock as the application's clock started the request,
// then advances it by the monotonic clock, so entries line up with the
// request even while a test travels in time.
func (c *collector) now() time.Time {
	return c.started.Add(time.Since(c.clock))
}

func (c *collector) addQuery(q query) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.finished && len(c.queries) < c.maxEntries {
		c.queries = append(c.queries, q)
	}
}

func (c *collector) addLog(entry logEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.finished && len(c.log) < c.maxEntries {
		c.log = append(c.log, entry)
	}
}

// finish returns what the request collected, and makes the collector drop
// what work that outlives the request adds later.
func (c *collector) finish() (time.Duration, []query, []logEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.finished = true
	queries, log := c.queries, c.log
	if queries == nil {
		queries = []query{}
	}
	if log == nil {
		log = []logEntry{}
	}

	return time.Since(c.clock), queries, log
}
