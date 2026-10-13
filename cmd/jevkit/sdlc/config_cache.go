package sdlc

import (
	"maps"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/JoshJancula/jevkit/internal/sdlc/enrollment"
	"github.com/JoshJancula/jevkit/internal/textutil"
)

type configStamp struct {
	size      int64
	mod       time.Time
	mode      os.FileMode
	statError string
	digest    string
}
type configCache[T any] struct {
	mu     sync.Mutex
	stamp  configStamp
	loaded bool
	value  T
	err    error
}

var configCaches sync.Map

func cachedConfig[T any](kind, path string, load func(string) (T, error)) (T, error) {
	var stamp configStamp
	if info, err := os.Stat(path); err == nil {
		stamp = configStamp{size: info.Size(), mod: info.ModTime(), mode: info.Mode()}
	} else {
		stamp.statError = err.Error()
	}
	// Some shared filesystems can preserve size and timestamps across a rewrite.
	// These files are small; checking their bytes keeps enforcement exact while
	// still avoiding repeated YAML parsing and validation.
	if raw, err := os.ReadFile(path); err == nil {
		stamp.digest = textutil.SHA256Hex(raw)
	} else {
		stamp.statError = err.Error()
	}
	value, _ := configCaches.LoadOrStore(kind+"\x00"+path, &configCache[T]{})
	cache := value.(*configCache[T])
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if !cache.loaded || cache.stamp != stamp {
		cache.value, cache.err = load(path)
		cache.stamp, cache.loaded = stamp, true
	}
	return cache.value, cache.err
}

func (a *App) policy() (enrollment.Policy, error) {
	p, err := cachedConfig("policy", a.sdlcPolicyPath(), enrollment.LoadPolicy)
	// Returned maps and slices are independent so command-local changes never
	// alter a later command's cached, validated configuration.
	p.Quorums = maps.Clone(p.Quorums)
	p.Roles = maps.Clone(p.Roles)
	for role, rule := range p.Roles {
		rule.Via = slices.Clone(rule.Via)
		rule.Runtimes = slices.Clone(rule.Runtimes)
		rule.WriteScopes = slices.Clone(rule.WriteScopes)
		p.Roles[role] = rule
	}
	return p, err
}

func (a *App) roster() (enrollment.Roster, error) {
	r, err := cachedConfig("roster", a.sdlcRosterPath(), enrollment.LoadRoster)
	r.Agents = slices.Clone(r.Agents)
	for i, agent := range r.Agents {
		agent.Roles = slices.Clone(agent.Roles)
		agent.WriteScopes = slices.Clone(agent.WriteScopes)
		agent.RoleRubrics = maps.Clone(agent.RoleRubrics)
		if agent.Tools != nil {
			tools := *agent.Tools
			if tools.Shell != nil {
				tools.Shell = new(*tools.Shell)
			}
			if tools.Web != nil {
				tools.Web = new(*tools.Web)
			}
			if tools.Delegate != nil {
				tools.Delegate = new(*tools.Delegate)
			}
			agent.Tools = &tools
		}
		r.Agents[i] = agent
	}
	return r, err
}
