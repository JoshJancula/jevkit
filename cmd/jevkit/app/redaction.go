package app

import (
	"context"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/JoshJancula/jevkit/internal/jev"
	"github.com/JoshJancula/jevkit/internal/redact"
	"github.com/JoshJancula/jevkit/internal/redact/audit"
	"github.com/JoshJancula/jevkit/internal/redact/config"
	"github.com/JoshJancula/jevkit/internal/textutil"
)

// redactionCaches holds one redactionCache per set of config inputs, shared
// by every App (and App copy) that reads the same files.
var redactionCaches sync.Map

// redactionCache holds the last loaded redaction config. Loading validates
// both config files against the schema and compiles every rule, so it is
// reused until either file changes or a different API key must be hidden.
type redactionCache struct {
	mu      sync.Mutex
	stamp   []fileStamp
	key     string
	cfg     *config.Config
	redact  *redact.Redactor
	loadErr error
}

type fileStamp struct {
	size int64
	mod  time.Time
}

func stampOf(paths ...string) []fileStamp {
	out := make([]fileStamp, len(paths))
	for i, p := range paths {
		if fi, err := os.Stat(p); err == nil {
			out[i] = fileStamp{size: fi.Size(), mod: fi.ModTime()}
		}
	}
	return out
}

// Redaction returns the user's resolved redaction config and a redactor that
// also hides the Jev API key returned by key (which may be nil). It reloads
// when the user or project config file changes.
func (a *App) Redaction(key func() (string, error)) (*config.Config, *redact.Redactor, error) {
	k := ""
	if key != nil {
		k, _ = key()
	}
	o := a.LoadOptions()
	stamp := stampOf(o.UserPath, o.ProjectPath)
	// The environment feeds env_values and the review switch, so it is part
	// of the cache identity along with the files.
	id := strings.Join([]string{o.UserPath, o.ProjectPath, o.SaltPath, textutil.SHA256Hex([]byte(strings.Join(o.Environ, "\x00")))}, "\x00")
	v, _ := redactionCaches.LoadOrStore(id, &redactionCache{})
	c := v.(*redactionCache)
	c.mu.Lock()
	defer c.mu.Unlock()
	if (c.cfg != nil || c.loadErr != nil) && c.key == k && slices.Equal(c.stamp, stamp) {
		return c.cfg, c.redact, c.loadErr
	}
	c.stamp, c.key = stamp, k
	c.cfg, c.redact, c.loadErr = nil, nil, nil
	cfg, err := config.Load(o)
	if err == nil {
		if k != "" {
			cfg.Options.Key = k
		}
		c.cfg = cfg
		c.redact, err = cfg.Redactor()
	}
	c.loadErr = err
	return c.cfg, c.redact, c.loadErr
}

// gateJev wraps client with the redaction gate: every request is redacted
// with the user's config, logged to the audit log and, in review mode,
// stored for `jevkit redact last` before it is sent.
func (a *App) gateJev(client jev.Asker, key func() (string, error)) jev.Asker {
	g := &audit.Gate{
		Inner: client,
		Load:  func() (*config.Config, *redact.Redactor, error) { return a.Redaction(key) },
		Agent: func(ctx context.Context) string {
			origin, _ := ctx.Value(originContextKey{}).(string)
			if agent, _ := ctx.Value(agentContextKey{}).(string); agent != "" {
				return origin + ":" + agent
			}
			return origin
		},
		Now: a.Now,
	}
	if a.StateHome() != "" {
		g.Log = &audit.Log{Path: a.AuditPath()}
		g.ReviewPath = a.ReviewPath()
	}
	return g
}
