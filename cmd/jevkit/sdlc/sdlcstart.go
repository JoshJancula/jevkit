package sdlc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/JoshJancula/jevkit/internal/textutil"

	"github.com/spf13/cobra"

	"github.com/JoshJancula/jevkit/cmd/jevkit/app"
	"github.com/JoshJancula/jevkit/internal/breaker"
	"github.com/JoshJancula/jevkit/internal/jev"
	"github.com/JoshJancula/jevkit/internal/keystore"
	"github.com/JoshJancula/jevkit/internal/redact"
	"github.com/JoshJancula/jevkit/internal/registry"
	"github.com/JoshJancula/jevkit/internal/sdlc/adaptive"
	"github.com/JoshJancula/jevkit/internal/sdlc/ledger"
	"github.com/JoshJancula/jevkit/internal/sdlc/route"
	"github.com/JoshJancula/jevkit/internal/sdlc/seed"
	"github.com/JoshJancula/jevkit/internal/sdlc/stageflow"
)

// sdlcWorkflowDir is the project's authored-workflow directory. There is no
// built-in embedded graph set or user-level workflow directory yet (that is
// the plan's phase 7); only .jevkit/sdlc/*.yaml under the project is
// resolved today.
func (a *App) sdlcWorkflowDir() string { return filepath.Join(a.WorkDir, ".jevkit", "sdlc") }

// sdlcRouter wires a route.Router the same way mcpServer wires the MCP
// server: same keystore, breaker, registry and redaction config, so
// availability and shadow-mode behave identically across both surfaces.
func (a *App) sdlcRouter() (*route.Router, error) {
	reg, err := registry.Load()
	if err != nil {
		return nil, err
	}
	cfg, err := a.JevConfig()
	if err != nil {
		return nil, err
	}
	store := a.Store()
	br := a.Breaker
	if br == nil {
		br = breaker.New(a.StateHome())
	}
	keyFn := func() (string, error) { k, _, err := store.Resolve(context.Background()); return k, err }
	client := app.UsageOrigin(a.GuardedJevClient(cfg, keyFn, br), "sdlc", "")
	loadRedactor := func() (*redact.Redactor, error) {
		_, r, err := a.Redaction(keyFn)
		return r, err
	}
	return route.New(route.Config{
		Decider: &registry.Decider{Registry: reg, StateDir: a.StateHome(), Getenv: a.Getenv},
		Client:  client,
		Redact: func(text string) (string, []redact.Hit, error) {
			r, err := loadRedactor()
			if err != nil {
				return "", nil, err
			}
			res, err := r.Apply(text)
			return res.Text, res.Hits, err
		},
		Unavailable: func(ctx context.Context) string {
			switch {
			case br.IsOpen():
				return "breaker-open"
			case cfg.Transport != jev.TransportFixture && store.Source(ctx) == keystore.SourceNone:
				return "no-key"
			}
			return ""
		},
	})
}

func (a *App) newRunID(now time.Time) string {
	if a.NewRunID != nil {
		return a.NewRunID()
	}
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("run-%s-%s", now.UTC().Format("20060102T150405Z"), hex.EncodeToString(b[:]))
}

func (a *App) sdlcStartCmd() *cobra.Command {
	var task, taskFile, format, profile, sessionStrategy string
	var files []string
	var selectOnly, delegate, auto bool
	c := &cobra.Command{
		Use:    "start [task-kind|workflow] --task \"...\" [--file path[=artifact]]...",
		Hidden: true,
		Short:  "check setup and create a run for an SDLC task",
		Long: `Start checks agent enrollment and policy, then saves a run and prints its ID.
It does not execute an agent. Use sdlc run for the ordinary one-command path.
Start is useful when you want to inspect the run before any agent executes,
or when a host integration will execute its assignments.

Choose feature, bugfix, review, or release for the adaptive flow; no workflow
file is needed.

To execute an adaptive run with enrolled CLI agents:
  jevkit sdlc resume RUN_ID

Custom stage workflows can ask authored Jev questions and route the same
enrolled agents. Host integrations use next and report to execute agents.`,
		Example: `  jevkit sdlc start feature --task "add rate limiting to the public API"
  jevkit sdlc resume RUN_ID
  jevkit sdlc start --task "the login page 500s when the session cookie is stale"
  jevkit sdlc start --task-file ./issue-4821.md
  jevkit sdlc start feature --task "implement this plan" --file ~/.claude/plans/rate-limiting.md=plan.md
  jevkit sdlc start --task "bump deps" --select-only`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a.sdlcAutoChoice = auto
			defer func() { a.sdlcAutoChoice = false }()
			if sessionStrategy != "" {
				if err := validateSessionStrategy(sessionStrategy); err != nil {
					return err
				}
				a.sdlcSessionChoice = sessionStrategy
				defer func() { a.sdlcSessionChoice = "" }()
			}
			if cmd.Flags().Changed("delegate-builtins") {
				a.sdlcDelegateChoice = &delegate
				defer func() { a.sdlcDelegateChoice = nil }()
			}
			var name string
			if len(args) == 1 {
				name = args[0]
			}
			return a.sdlcStart(cmd.Context(), name, task, taskFile, files, selectOnly, format, profile)
		},
	}
	c.Flags().StringVar(&task, "task", "", "the task statement, inline")
	c.Flags().StringVar(&taskFile, "task-file", "", "path to a file holding the task statement, or - for stdin")
	c.Flags().StringArrayVar(&files, "file", nil, "seed a pre-existing document as a run artifact: path or path=artifact (repeatable)")
	c.Flags().BoolVar(&selectOnly, "select-only", false, "classify and print the outcome; create no run")
	c.Flags().StringVar(&format, "format", "text", "output format: text or json")
	c.Flags().StringVar(&profile, "policy", "", "adaptive policy profile: lean, collaborative or assured (default lean)")
	c.Flags().StringVar(&sessionStrategy, "session-strategy", "", "session policy: auto, fresh, resume or compact")
	c.Flags().BoolVar(&delegate, "delegate-builtins", false, "enable or disable automatic built-in delegation for this run")
	c.Flags().BoolVar(&auto, "auto", false, "continue through implementation without human plan approval")
	return c
}

func (a *App) sdlcStart(ctx context.Context, workflowName, task, taskFile string, fileArgs []string, selectOnly bool, format, profile string) error {
	var restore func()
	var err error
	workflowName, taskFile, fileArgs, restore, err = a.sdlcProjectInputs(workflowName, taskFile, fileArgs)
	if err != nil {
		return app.Failf("%v", err)
	}
	defer restore()
	return a.sdlcStartWithRunID(ctx, workflowName, task, taskFile, fileArgs, selectOnly, format, profile, nil, false)
}

// sdlcStartWithRunID is shared by start and run.
func (a *App) sdlcStartWithRunID(ctx context.Context, workflowName, task, taskFile string, fileArgs []string, selectOnly bool, format, profile string, created *string, drive bool) error {
	if err := app.ValidateFormat(format); err != nil {
		return err
	}
	if (task == "") == (taskFile == "") {
		return app.Usagef("exactly one of --task or --task-file is required")
	}
	if taskFile != "" {
		t, err := app.ReadInputSource(a.App, taskFile)
		if err != nil {
			return err
		}
		task = t
	}
	if task == "" {
		return app.Usagef("the task must not be empty")
	}

	parsedFiles := make([]seed.FileArg, 0, len(fileArgs))
	for _, raw := range fileArgs {
		fa, err := seed.ParseFileArg(raw)
		if err != nil {
			return app.Usagef("%v", err)
		}
		parsedFiles = append(parsedFiles, fa)
	}
	previousAllowRead := a.sdlcAllowRead
	a.sdlcAllowRead = nil
	if taskFile != "" && taskFile != "-" {
		if absolute, err := filepath.Abs(taskFile); err == nil {
			a.sdlcAllowRead = append(a.sdlcAllowRead, absolute)
		}
	}
	for _, file := range parsedFiles {
		if absolute, err := filepath.Abs(file.Path); err == nil {
			a.sdlcAllowRead = append(a.sdlcAllowRead, absolute)
		}
	}
	defer func() { a.sdlcAllowRead = previousAllowRead }()
	if !selectOnly {
		if drive && workflowName == "" {
			if _, err := a.sdlcAvailableWorkflows(); err != nil {
				return app.Failf("%v", err)
			}
		}
		if profile == "" {
			profile = "lean"
		}
		pf, err := a.sdlcPreflight(profile, a.cliReach())
		if err != nil {
			return app.Failf("sdlc setup: %v", err)
		}
		if len(pf.Missing) > 0 {
			return app.Failf("policy %s cannot start: %s", profile, strings.Join(pf.Missing, "; "))
		}
		choice, err := a.chooseSDLCRuntimeIntegration(ctx, format == "text")
		if err != nil {
			return app.Failf("SDLC integrations: %v", err)
		}
		previousChoice := a.sdlcRuntimeChoice
		a.sdlcRuntimeChoice = choice
		defer func() { a.sdlcRuntimeChoice = previousChoice }()
		if drive && workflowName == "" {
			wf, selection, err := a.resolveWorkflow(ctx, "", task)
			if err != nil {
				return err
			}
			var startErr error
			if wf.Builtin {
				startErr = a.startAdaptive(wf.Name, task, parsedFiles, profile, pf, format, created, drive)
			} else {
				startErr = a.startStageFlow(wf, task, parsedFiles, profile, pf, format, created, drive)
			}
			if startErr != nil {
				return startErr
			}
			if created != nil && *created != "" {
				store := a.RunStore(*created)
				run, err := store.ReadRun()
				if err != nil {
					return err
				}
				run.SelectionReason = "selected " + wf.Name + " from task"
				if err := store.WriteRun(run); err != nil {
					return err
				}
				d := ledger.Decision{RunID: run.RunID, Kind: "workflow-selection", Stage: run.Adaptive.Stage, Trigger: "task supplied without workflow", Choice: wf.Name, Next: "start workflow"}
				if selection != nil {
					d.Confidence = &selection.Decision.Confidence
					d.Outcome = selection.Decision.Decision
					d.Detail = selection.Decision.Reason
					if !selection.Available {
						d.Outcome = "Jev unavailable; policy fallback"
					}
				} else {
					d.Outcome = "only eligible workflow"
				}
				if all, err := a.sdlcAvailableWorkflows(); err == nil {
					d.Rubrics = map[string]string{}
					for _, item := range all {
						d.Candidates = append(d.Candidates, ledger.Candidate{ID: item.Name})
						d.Rubrics[item.Name] = item.W.Description
					}
				}
				if err := a.recordDecision(store, d); err != nil {
					return err
				}
			}
			return nil
		}
		if workflowName != "" && !a.useAdaptiveStart(workflowName) {
			wf, err := a.resolveWorkflowByName(workflowName)
			if err != nil {
				return app.Failf("%v", err)
			}
			return a.startStageFlow(wf, task, parsedFiles, profile, pf, format, created, drive)
		}
		if a.useAdaptiveStart(workflowName) || profile != "lean" {
			if workflowName == "" {
				kind, err := a.selectAdaptiveKind(ctx, task)
				if err != nil {
					return err
				}
				workflowName = kind
			}
			return a.startAdaptive(workflowName, task, parsedFiles, profile, pf, format, created, drive)
		}
	}

	wf, dec, err := a.resolveWorkflow(ctx, workflowName, task)
	if err != nil {
		return err
	}
	if dec != nil && !dec.Available && format != "json" {
		a.Errf("jevkit: sdlc start: workflow selection: jev unavailable (%s); used declared default\n", dec.Decision.Reason)
	}

	if selectOnly {
		return a.printSelection(wf, dec, format)
	}
	pf, err := a.sdlcPreflight(profile, a.cliReach())
	if err != nil {
		return app.Failf("sdlc setup: %v", err)
	}
	if len(pf.Missing) > 0 {
		return app.Failf("policy %s cannot start: %s", profile, strings.Join(pf.Missing, "; "))
	}
	if wf.Builtin {
		return a.startAdaptive(wf.Name, task, parsedFiles, profile, pf, format, created, drive)
	}
	return a.startStageFlow(wf, task, parsedFiles, profile, pf, format, created, drive)
}

func (a *App) startStageFlow(wf availableWorkflow, task string, files []seed.FileArg, profile string, pf preflight, format string, created *string, drive bool) error {
	if err := a.validateSpawnTargets(wf); err != nil {
		return app.Failf("%v", err)
	}
	if len(pf.Missing) > 0 {
		return app.Failf("policy %s cannot start: %s", profile, strings.Join(pf.Missing, "; "))
	}
	if len(files) > 0 {
		return app.Usagef("custom stage workflows do not accept --file; describe the task with --task or --task-file")
	}
	p, _, err := a.sdlcEnrollment()
	if err != nil {
		return app.Failf("%v", err)
	}
	st, err := adaptive.New(wf.Name, profile, pf.Quorum, p.MaxConcurrent, p.MaxRevisions)
	if err != nil {
		return app.Failf("%v", err)
	}
	st.MaxAssignments, st.MaxEstimatedCostUSD = p.MaxAssignments, p.MaxEstimatedCostUSD
	flow, err := stageflow.New(*wf.W, &st)
	if err != nil {
		return app.Failf("%v", err)
	}
	raw, err := os.ReadFile(wf.Path)
	if err != nil {
		return app.Failf("read workflow: %v", err)
	}
	now := a.Clock()
	runID := a.newRunID(now)
	ts := now.UTC().Format(time.RFC3339)
	run := ledger.Run{RunID: runID, WorkDir: a.WorkDir, AllowRead: append([]string(nil), a.sdlcAllowRead...), Workflow: wf.Name, GraphSHA256: textutil.SHA256Hex(raw), Task: task, CreatedAt: ts, UpdatedAt: ts, Adaptive: &st, StageFlow: &flow, TreeUsage: &ledger.TreeUsage{}, SessionStrategy: a.sdlcSessionChoice, RuntimeIntegration: a.sdlcRuntimeChoice, RequirePlanApproval: !a.sdlcAutoChoice}
	snapshotBudget(&run, p)
	run.DelegateBuiltins, err = a.sdlcDelegationAllowed(p)
	if err != nil {
		return err
	}
	if err := a.RunStore(runID).WriteRun(run); err != nil {
		return app.Failf("create run: %v", err)
	}
	if created != nil {
		*created = runID
	}
	if format == "json" {
		data, _ := json.MarshalIndent(run, "", "  ")
		a.Outf("%s\n", data)
	} else {
		verb := "created"
		if drive {
			verb = "started"
		}
		a.Outf("run %s %s (workflow %s, policy %s; first stage %s)\n", runID, verb, wf.Name, profile, flow.Current)
		a.Outf("  Limits: %s; %d stage transitions\n", sdlcLimitSummary(p), flow.Workflow.MaxSteps)
		if !drive {
			a.Outf("  Continue: jevkit sdlc resume %s\n", runID)
		}
	}
	return nil
}

func (a *App) selectAdaptiveKind(ctx context.Context, task string) (string, error) {
	criteria := map[string]string{}
	for _, name := range adaptive.TaskKinds {
		criteria[name] = adaptive.TaskKindDescription(name)
	}
	r, err := a.sdlcRouter()
	if err != nil {
		return "", app.Failf("%v", err)
	}
	res, err := r.Decide(ctx, "sdlc.workflow-selection", task, route.CriteriaFromRubrics(criteria))
	if err != nil {
		return "", app.Failf("%v", err)
	}
	if (res.Decision.Decision == registry.Act || res.Decision.Decision == registry.Gather) && res.Decision.Chosen != nil {
		if _, ok := criteria[*res.Decision.Chosen]; ok {
			return *res.Decision.Chosen, nil
		}
	}
	a.Errf("jevkit: sdlc start: task kind uncertain; using feature context (specify feature, bugfix, review or release to choose)\n")
	return "feature", nil
}

// A project-authored workflow takes precedence over a built-in task kind.
func (a *App) useAdaptiveStart(name string) bool {
	if name != "" {
		if _, err := os.Stat(name); err == nil {
			return false
		}
		for _, ext := range []string{".yaml", ".yml"} {
			if !isProjectWorkflowFile(name + ext) {
				continue
			}
			if _, err := os.Stat(filepath.Join(a.sdlcWorkflowDir(), name+ext)); err == nil {
				return false
			}
		}
		return true
	}
	entries, err := os.ReadDir(a.sdlcWorkflowDir())
	if err != nil {
		return true
	}
	for _, e := range entries {
		if !e.IsDir() && isProjectWorkflowFile(e.Name()) {
			return false
		}
	}
	return true
}

func (a *App) startAdaptive(name, task string, files []seed.FileArg, profile string, pf preflight, format string, created *string, drive bool) error {
	if name == "" {
		name = "feature"
	}
	switch name {
	case "feature", "bugfix", "review", "release":
	default:
		return app.Usagef("adaptive task kind must be feature, bugfix, review or release")
	}
	p, _, err := a.sdlcEnrollment()
	if err != nil {
		return app.Failf("%v", err)
	}
	st, err := adaptive.New(name, profile, pf.Quorum, p.MaxConcurrent, p.MaxRevisions)
	if err != nil {
		return app.Failf("%v", err)
	}
	st.MaxAssignments = p.MaxAssignments
	st.MaxEstimatedCostUSD = p.MaxEstimatedCostUSD
	contents := map[string][]byte{}
	for _, f := range files {
		artifact := f.Artifact
		if artifact == "" {
			artifact = filepath.Base(f.Path)
		}
		clean := filepath.Clean(artifact)
		if artifact == "" || artifact == "." || filepath.IsAbs(artifact) || clean != artifact || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return app.Usagef("--file needs a valid artifact name")
		}
		if _, dup := contents[artifact]; dup {
			return app.Usagef("duplicate artifact %q", artifact)
		}
		data, err := os.ReadFile(f.Path)
		if err != nil {
			if after, ok := strings.CutPrefix(f.Path, filepath.Base(a.WorkDir)+string(filepath.Separator)); ok {
				local := after
				if _, localErr := os.Stat(local); localErr == nil {
					return app.Failf("seed %s: %v; from %s use --file %s", f.Path, err, a.WorkDir, local)
				}
			}
			return app.Failf("seed %s: %v", f.Path, err)
		}
		contents[artifact] = data
		if artifact == "spec.md" || artifact == "plan.md" {
			st.PlanRevision = textutil.SHA256Hex(data)
			st.Stage = adaptive.Implementing
		}
		if artifact == adaptive.ArtifactChecks {
			st.ChecksRevision = textutil.SHA256Hex(data)
		}
		if artifact == adaptive.ArtifactSubtasks {
			st.SubtasksRevision = textutil.SHA256Hex(data)
		}
		if artifact == "patch.diff" {
			st.DiffRevision = textutil.SHA256Hex(data)
			st.Stage = adaptive.Verifying
		}
	}
	if st.PlanRevision != "" {
		if _, ok := contents[adaptive.ArtifactChecks]; !ok {
			raw := emptyChecksBytes()
			contents[adaptive.ArtifactChecks] = raw
			st.ChecksRevision = textutil.SHA256Hex(raw)
		}
		if _, ok := contents[adaptive.ArtifactSubtasks]; !ok {
			raw := emptySubtasksBytes()
			contents[adaptive.ArtifactSubtasks] = raw
			st.SubtasksRevision = textutil.SHA256Hex(raw)
		}
	}
	now := a.Clock()
	runID := a.newRunID(now)
	store := a.RunStore(runID)
	ts := now.UTC().Format(time.RFC3339)
	run := ledger.Run{RunID: runID, WorkDir: a.WorkDir, AllowRead: append([]string(nil), a.sdlcAllowRead...), Workflow: name, Task: task, CreatedAt: ts, UpdatedAt: ts, Adaptive: &st, TreeUsage: &ledger.TreeUsage{}, SessionStrategy: a.sdlcSessionChoice, RuntimeIntegration: a.sdlcRuntimeChoice, RequirePlanApproval: !a.sdlcAutoChoice}
	snapshotBudget(&run, p)
	run.DelegateBuiltins, err = a.sdlcDelegationAllowed(p)
	if err != nil {
		return err
	}
	if drive && a.SdlcExecutor == nil {
		if _, err := gitWorktreeRoot(a.WorkDir); err != nil {
			return app.Failf("SDLC CLI runs require a Git repository; run from the project directory or pass --task-file inside that repository")
		}
		if !gitHasHEAD(a.WorkDir) {
			return app.Failf("SDLC CLI runs require an initial Git commit in %s", a.WorkDir)
		}
	}
	if err := store.WriteRun(run); err != nil {
		return app.Failf("create run: %v", err)
	}
	for artifact, data := range contents {
		if err := store.WriteArtifact(artifact, data); err != nil {
			return app.Failf("store artifact %s: %v", artifact, err)
		}
	}
	if created != nil {
		*created = runID
	}
	if format == "json" {
		data, _ := json.MarshalIndent(run, "", "  ")
		a.Outf("%s\n", data)
	} else {
		verb := "created"
		if drive {
			verb = "started"
		}
		a.Outf("run %s %s (task kind %s, policy %s; first step %s)\n", runID, verb, name, profile, st.Role())
		a.Outf("  Limits: %s\n", sdlcLimitSummary(p))
		if !drive {
			a.Outf("  Continue: jevkit sdlc resume %s\n", runID)
		}
	}
	return nil
}

func (a *App) printSelection(wf availableWorkflow, dec *route.Result, format string) error {
	if format == "json" {
		out := map[string]any{"workflow": wf.Name, "path": wf.Path}
		if dec != nil {
			out["decision"] = dec.Decision
			out["available"] = dec.Available
		}
		b, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return app.Failf("%v", err)
		}
		a.Outf("%s\n", b)
		return nil
	}
	if dec == nil {
		a.Outf("workflow: %s (named explicitly; no selection made)\n", wf.Name)
		return nil
	}
	a.Outf("workflow: %s (decision=%s confidence=%.2f available=%v)\n", wf.Name, dec.Decision.Decision, dec.Decision.Confidence, dec.Available)
	return nil
}
