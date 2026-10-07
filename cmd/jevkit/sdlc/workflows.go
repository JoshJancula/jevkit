package sdlc

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/JoshJancula/jevkit/cmd/jevkit/app"
	"github.com/JoshJancula/jevkit/internal/registry"
	"github.com/JoshJancula/jevkit/internal/sdlc/route"
	"github.com/JoshJancula/jevkit/internal/sdlc/spec"
)

type availableWorkflow struct {
	Name    string
	Path    string
	Builtin bool
	W       *spec.Workflow
}

// sdlcAvailableWorkflows lists every workflow sdlc start can select among:
// workflow YAML files under the project's SDLC directory, plus every embedded
// built-in the project hasn't already defined under the same name (a
// project's own file always wins — a built-in is usable as-is, but a project
// that wants to diverge from it just names its file the same as the
// built-in, no `sdlc create` required first). A project file that fails to
// load is a hard error naming it: unlike native agent discovery, an authored
// workflow the project checked in is expected to be valid, not best-effort.
func (a *App) sdlcAvailableWorkflows() ([]availableWorkflow, error) {
	dir := a.sdlcWorkflowDir()
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && isProjectWorkflowFile(e.Name()) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	out := make([]availableWorkflow, 0, len(names)+len(spec.BuiltinNames()))
	seen := map[string]bool{}
	for _, name := range names {
		path := filepath.Join(dir, name)
		w, err := a.loadWorkflowFile(path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out = append(out, availableWorkflow{Name: w.Name, Path: path, W: w})
		seen[w.Name] = true
	}
	for _, name := range spec.BuiltinNames() {
		if seen[name] {
			continue
		}
		w, _, err := spec.Builtin(name)
		if err != nil {
			return nil, err
		}
		out = append(out, availableWorkflow{Name: name, Builtin: true, W: w})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// The SDLC directory also holds configuration YAML. Those files are never
// selectable workflows, even though they share the same extension.
func isProjectWorkflowFile(name string) bool {
	ext := filepath.Ext(name)
	if ext != ".yaml" && ext != ".yml" {
		return false
	}
	switch strings.TrimSuffix(name, ext) {
	case "agents", "policy", "roster":
		return false
	}
	return true
}

// resolveWorkflowByName resolves a positional workflow argument, in order: a
// literal existing file path, <name> under the project's workflow
// directory, then an embedded built-in named name.
func (a *App) resolveWorkflowByName(name string) (availableWorkflow, error) {
	if st, err := os.Stat(name); err == nil && !st.IsDir() {
		w, err := a.loadWorkflowFile(name)
		if err != nil {
			return availableWorkflow{}, err
		}
		return availableWorkflow{Name: w.Name, Path: name, W: w}, nil
	}
	if name != "agents" && name != "policy" && name != "roster" {
		for _, ext := range []string{".yaml", ".yml"} {
			path := filepath.Join(a.sdlcWorkflowDir(), name+ext)
			if st, err := os.Stat(path); err == nil && !st.IsDir() {
				w, err := a.loadWorkflowFile(path)
				if err != nil {
					return availableWorkflow{}, fmt.Errorf("%s: %w", path, err)
				}
				return availableWorkflow{Name: w.Name, Path: path, W: w}, nil
			}
		}
	}
	if w, ok, err := spec.Builtin(name); ok {
		if err != nil {
			return availableWorkflow{}, err
		}
		return availableWorkflow{Name: name, Builtin: true, W: w}, nil
	}
	return availableWorkflow{}, fmt.Errorf("workflow %q: not a file, not found at %s, and not a built-in (%s)",
		name, filepath.Join(a.sdlcWorkflowDir(), name+".yaml"), strings.Join(spec.BuiltinNames(), ", "))
}

// resolveWorkflow resolves the workflow to start: a named one skips
// selection entirely (no Jev call), matching "named workflow skips selection
// entirely" — dec is nil in that case. An omitted name selects among every
// workflow under .jevkit/sdlc/, via Jev when there is more than one.
func (a *App) resolveWorkflow(ctx context.Context, name, task string) (availableWorkflow, *route.Result, error) {
	if name != "" {
		wf, err := a.resolveWorkflowByName(name)
		return wf, nil, err
	}
	all, err := a.sdlcAvailableWorkflows()
	if err != nil {
		return availableWorkflow{}, nil, app.Failf("%v", err)
	}
	if len(all) == 0 {
		return availableWorkflow{}, nil, app.Failf("no workflows available: define one under %s, or name one explicitly", a.sdlcWorkflowDir())
	}
	if len(all) == 1 {
		return all[0], nil, nil
	}

	criteria := make(map[string]string, len(all))
	byName := make(map[string]availableWorkflow, len(all))
	for _, wf := range all {
		criteria[wf.Name] = wf.W.Description
		byName[wf.Name] = wf
	}
	r, err := a.sdlcRouter()
	if err != nil {
		return availableWorkflow{}, nil, app.Failf("%v", err)
	}
	res, err := r.Decide(ctx, "sdlc.workflow-selection", task, route.CriteriaFromRubrics(criteria))
	if err != nil {
		return availableWorkflow{}, nil, app.Failf("%v", err)
	}

	switch res.Decision.Decision {
	case registry.Act:
		wf, ok := byName[*res.Decision.Chosen]
		if !ok {
			return availableWorkflow{}, nil, app.Failf("internal error: chosen workflow %q not found", *res.Decision.Chosen)
		}
		return wf, &res, nil
	case registry.Gather:
		wf, ok := byName[*res.Decision.Chosen]
		if !ok {
			return availableWorkflow{}, nil, refuseWorkflowSelection(all, res)
		}
		if a.Confirm == nil {
			return availableWorkflow{}, nil, refuseWorkflowSelection(all, res)
		}
		ok2, err := a.Confirm(fmt.Sprintf("Use workflow %q (confidence %.2f)?", wf.Name, res.Decision.Confidence))
		if err != nil || !ok2 {
			return availableWorkflow{}, nil, refuseWorkflowSelection(all, res)
		}
		return wf, &res, nil
	default: // fallback
		return availableWorkflow{}, nil, refuseWorkflowSelection(all, res)
	}
}

// refuseWorkflowSelection is the plan's own deliberate exception to
// "in-graph nodes fall back to a default": there is no author-declared
// default across workflows, so low confidence at the top level refuses
// rather than guesses.
func refuseWorkflowSelection(all []availableWorkflow, res route.Result) error {
	names := make([]string, 0, len(all))
	for _, wf := range all {
		names = append(names, wf.Name)
	}
	sort.Strings(names)
	return app.Failf("could not confidently select a workflow (decision=%s, confidence=%.2f): name one explicitly. candidates: %s",
		res.Decision.Decision, res.Decision.Confidence, strings.Join(names, ", "))
}
