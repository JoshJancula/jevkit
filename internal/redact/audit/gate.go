package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/JoshJancula/jevkit/internal/jev"
	"github.com/JoshJancula/jevkit/internal/redact"
	"github.com/JoshJancula/jevkit/internal/redact/config"
)

type subjectsKey struct{}

// WithSubjects labels the command lines or source paths whose data is being
// sent. Nested callers retain the subjects supplied by their callers.
func WithSubjects(ctx context.Context, subjects ...string) context.Context {
	previous, _ := ctx.Value(subjectsKey{}).([]string)
	combined := append(append([]string(nil), previous...), subjects...)
	return context.WithValue(ctx, subjectsKey{}, combined)
}

// Gate wraps a Jev client so that every request is redacted with the user's
// config, recorded in the audit log and, in review mode, kept in the review
// store before it is sent. What cannot be audited is not sent.
//
// Callers still redact their own fields first and report it with Note. The
// gate's pass catches anything they missed; placeholders are never
// re-redacted, so a second pass leaves already-redacted text unchanged.
type Gate struct {
	Inner jev.Asker
	// Load returns the resolved redaction config and its redactor. It is
	// called on every send so config edits apply without a restart.
	Load func() (*config.Config, *redact.Redactor, error)
	Log  *Log
	// ReviewPath is the review store file; empty disables review mode.
	ReviewPath string
	// Agent labels a send from its context, such as the calling hook.
	Agent func(ctx context.Context) string
	Now   func() time.Time
}

// Ask redacts req.State, records the send and forwards it to Inner.
func (g *Gate) Ask(ctx context.Context, req jev.Request) (*jev.Response, error) {
	cfg, r, err := g.Load()
	if err != nil {
		return nil, fmt.Errorf("redaction config: %w", err)
	}
	subjects, _ := ctx.Value(subjectsKey{}).([]string)
	for _, subject := range subjects {
		if subject == "" {
			continue
		}
		if pattern, ok := cfg.NeverSend.Match(subject); ok {
			return nil, fmt.Errorf("not sent: matches never_send pattern %q", pattern)
		}
	}

	hits, saved := take(ctx)
	before := len(req.State) + saved
	var gateHits []redact.Hit
	if req.State, gateHits, err = redactState(r, req.State); err != nil {
		return nil, err
	}
	for _, h := range gateHits {
		hits[h.RuleID] += h.Count
	}
	now := time.Now()
	if g.Now != nil {
		now = g.Now()
	}
	agent := ""
	if g.Agent != nil {
		agent = g.Agent(ctx)
	}
	if g.Log != nil {
		rec := Record{Time: now, Agent: agent, QuestionSet: req.QuestionSetID, BytesBefore: before, BytesAfter: len(req.State), Hits: hits}
		if err := g.Log.Append(rec); err != nil {
			return nil, fmt.Errorf("audit log: %w", err)
		}
	}
	if g.ReviewPath != "" {
		rv := &Review{Path: g.ReviewPath, Enabled: cfg.Review, Max: cfg.ReviewMax, TTL: cfg.ReviewTTL, Now: g.Now}
		if err := rv.Add(Entry{Time: now, Agent: agent, QuestionSet: req.QuestionSetID, Payload: req.State}); err != nil {
			return nil, fmt.Errorf("review store: %w", err)
		}
	}
	return g.Inner.Ask(ctx, req)
}

// redactState redacts a request's state, which is plain text or literal JSON
// (see jev.Request). The state is only rewritten when redaction changed it,
// so already-clean JSON keeps its exact bytes.
func redactState(r *redact.Redactor, state string) (string, []redact.Hit, error) {
	trimmed := bytes.TrimSpace([]byte(state))
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[' || trimmed[0] == '"') && json.Valid(trimmed) {
		out, hits, err := r.ApplyJSON(trimmed)
		if err != nil || len(hits) == 0 {
			return state, nil, err
		}
		return string(out), hits, nil
	}
	res, err := r.Apply(state)
	if err != nil {
		return "", nil, err
	}
	return res.Text, res.Hits, nil
}
