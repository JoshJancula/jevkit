package audit

import (
	"context"
	"sync"

	"github.com/JoshJancula/jevkit/internal/redact"
)

// Callers redact their own fields before a send (before bounding them, so a
// secret is never cut in half), which leaves nothing for the gate's final
// pass to count. Track and Note carry those redactions to the gate through
// the request context, so the audit line covers the whole send.

type collectorKey struct{}

type collector struct {
	mu    sync.Mutex
	hits  map[string]int
	saved int // bytes removed by redaction
}

// Track returns a context in which Note records redactions for the gate.
// Entry points (a hook, an MCP tool call, a CLI command) call it once.
func Track(ctx context.Context) context.Context {
	if _, ok := ctx.Value(collectorKey{}).(*collector); ok {
		return ctx
	}
	return context.WithValue(ctx, collectorKey{}, &collector{hits: map[string]int{}})
}

// Note records that original was redacted to redacted with hits, for the
// next send made with ctx. It does nothing outside Track.
func Note(ctx context.Context, original, redacted string, hits []redact.Hit) {
	c, ok := ctx.Value(collectorKey{}).(*collector)
	if !ok {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, h := range hits {
		c.hits[h.RuleID] += h.Count
	}
	c.saved += len(original) - len(redacted)
}

// take drains what Note collected, so each send is credited only with the
// redactions made since the previous one.
func take(ctx context.Context) (hits map[string]int, saved int) {
	hits = map[string]int{}
	c, ok := ctx.Value(collectorKey{}).(*collector)
	if !ok {
		return hits, 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	hits, c.hits = c.hits, hits
	saved, c.saved = c.saved, 0
	return hits, saved
}
