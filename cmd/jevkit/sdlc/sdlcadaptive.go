package sdlc

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/JoshJancula/jevkit/internal/textutil"

	"github.com/spf13/cobra"

	"github.com/JoshJancula/jevkit/cmd/jevkit/app"
	"github.com/JoshJancula/jevkit/internal/registry"
	"github.com/JoshJancula/jevkit/internal/sdlc/adaptive"
	"github.com/JoshJancula/jevkit/internal/sdlc/enrollment"
	"github.com/JoshJancula/jevkit/internal/sdlc/ledger"
	"github.com/JoshJancula/jevkit/internal/sdlc/route"
	"github.com/JoshJancula/jevkit/internal/sdlc/stageflow"
	"github.com/JoshJancula/jevkit/internal/sdlc/worker"
)

func (a *App) adaptiveCandidates(st adaptive.State, reach enrollment.Reach) ([]enrollment.Candidate, error) {
	p, r, err := a.sdlcEnrollment()
	if err != nil {
		return nil, err
	}
	q, err := p.Quorum(st.Profile)
	if err != nil {
		return nil, err
	}
	if q > st.Quorum {
		return nil, fmt.Errorf("project policy now requires quorum %d; run was started with %d", q, st.Quorum)
	}
	excluded := map[string]bool{}
	maps.Copy(excluded, st.Excluded)
	if st.Stage == adaptive.Assessing || st.Stage == adaptive.Specializing && st.Role() != "research" {
		for _, v := range st.Assessments {
			if v.Revision == st.DiffRevision {
				excluded[v.AgentID] = true
			}
		}
		for _, v := range st.Pending() {
			excluded[v.AgentID] = true
		}
	}
	candidates := enrollment.Eligible(p, r, reach, enrollment.Requirement{Role: st.Role(), Write: st.Stage == adaptive.Implementing, Excluded: excluded})
	withoutFailedBindings := candidates[:0]
	for _, c := range candidates {
		if !st.ExcludedBindings[c.Binding] && !st.HandoffExcluded[c.Binding] && !st.ExcludedRuntimes[c.Agent.Runtime] {
			withoutFailedBindings = append(withoutFailedBindings, c)
		}
	}
	candidates = withoutFailedBindings
	if (st.Stage == adaptive.Assessing || st.Stage == adaptive.Specializing && st.Role() != "research") &&
		st.LastImplementerBinding != "" {
		independent := make([]enrollment.Candidate, 0, len(candidates))
		for _, c := range candidates {
			if c.Binding != st.LastImplementerBinding {
				independent = append(independent, c)
			}
		}
		candidates = independent
	}
	if st.Stage == adaptive.Assessing || st.Stage == adaptive.Specializing && st.Role() != "research" {
		used := map[string]bool{}
		for _, v := range st.Assessments {
			if v.Revision == st.DiffRevision {
				used[v.Binding] = true
			}
		}
		for _, v := range st.Pending() {
			used[v.Binding] = true
		}
		filtered := candidates[:0]
		for _, c := range candidates {
			if !used[c.Binding] {
				filtered = append(filtered, c)
			}
		}
		candidates = filtered
	}
	return candidates, nil
}

func (a *App) sdlcNextCmd() *cobra.Command {
	return &cobra.Command{Use: "next <run-id>", Hidden: true, Short: "host integration: reserve the next agent assignment as JSON", Args: cobra.ExactArgs(1),
		Long: `Use next when building a host integration that executes agents itself.
It reads the run's current work stage (plan, implement, or assess), chooses an
eligible enrolled agent, and reserves an invocation. Its JSON response tells
the host which agent and task to run. It does not launch an agent.

At a custom workflow question stage, use sdlc resume RUN_ID --step to ask Jev and advance
to the selected stage.

After the host finishes that invocation, call sdlc report with the returned
invocation ID and outcome. Ordinary CLI users use sdlc run and resume;
those commands handle both assignment and execution.`,
		Example: "  jevkit sdlc next RUN_ID\n  jevkit sdlc report RUN_ID --invocation INVOCATION_ID --agent AGENT_ID --outcome planned --file plan.md",
		RunE:    func(cmd *cobra.Command, args []string) error { return a.sdlcNext(cmd.Context(), args[0]) }}
}

func (a *App) sdlcNext(ctx context.Context, runID string) error {
	assignment, err := a.sdlcAssignNext(ctx, runID)
	if err != nil {
		return err
	}
	if assignment != nil {
		data, _ := json.Marshal(assignment)
		a.Outf("%s\n", data)
	}
	return nil
}

func (a *App) sdlcAssignNext(ctx context.Context, runID string) (*adaptive.Assignment, error) {
	if !app.RunIDPattern.MatchString(runID) {
		return nil, app.Usagef("invalid run ID")
	}
	store := a.RunStore(runID)
	var assignment *adaptive.Assignment
	err := store.WithRunLock(func() error {
		var innerErr error
		assignment, innerErr = a.sdlcAssignNextLocked(ctx, runID, store)
		return innerErr
	})
	return assignment, err
}

func (a *App) sdlcAssignNextLocked(ctx context.Context, runID string, store *ledger.Store) (*adaptive.Assignment, error) {
	run, err := store.ReadRun()
	if err != nil {
		return nil, app.Failf("read run: %v", err)
	}
	if run.Adaptive == nil {
		return nil, app.Failf("run %s has an unsupported run format", runID)
	}
	if run.StageFlow != nil {
		if err := stageflow.MigrateSaved(run.StageFlow); err != nil {
			return nil, app.Failf("%v", err)
		}
	}
	if run.StageFlow != nil && run.Adaptive.Stage == "question" {
		return nil, app.Failf("run %s is at question %s; use sdlc resume %s --step to ask Jev", runID, run.StageFlow.Current, runID)
	}
	if run.StageFlow != nil && run.Adaptive.Stage == "spawn" {
		return nil, app.Failf("run %s is at workflow stage %s; use sdlc resume %s --step to run it", runID, run.StageFlow.Current, runID)
	}
	st := *run.Adaptive
	// Approved fan-out graphs are owned by the supervisor scheduler/integrator.
	// Host next must not assign a free implementer that bypasses them.
	if st.Stage == adaptive.Implementing {
		if _, _, ok, ferr := a.approvedFanoutGraph(run, store); ferr != nil {
			return nil, app.Failf("%v", ferr)
		} else if ok {
			return nil, app.Failf("run %s has an approved fan-out graph; use sdlc drive/resume so the supervisor scheduler and integrator own subtask work", runID)
		}
	}
	if paused, err := a.sdlcPlanApprovalGateLocked(run, store); err != nil {
		return nil, err
	} else if paused {
		run, err = store.ReadRun()
		if err != nil {
			return nil, err
		}
		if run.Adaptive != nil && run.Adaptive.Outcome == adaptive.OutcomeCommandAuthorizationRequired {
			return nil, app.Failf("run %s paused: authorize planner-proposed commands before continuing; use jevkit sdlc resume %s --authorize-checks", runID, runID)
		}
		return nil, app.Failf("run %s paused: approve the saved plan before implementation", runID)
	}
	// Supervisor-owned verification after implementation, before assessor assignment.
	if st.Stage == adaptive.Verifying {
		ran, verr := a.sdlcEnsureVerification(ctx, store, &run)
		if verr != nil {
			return nil, verr
		}
		if ran {
			fresh, rerr := store.ReadRun()
			if rerr != nil {
				return nil, app.Failf("read run after verification: %v", rerr)
			}
			run = fresh
			if run.Adaptive == nil {
				return nil, app.Failf("run %s lost adaptive state after verification", runID)
			}
			st = *run.Adaptive
		} else if st.Stage == adaptive.Verifying {
			// Already-valid receipts still advance verifying → assessing.
			if err := adaptive.ApplyVerificationResult(&st, adaptive.VerificationRecord{
				Status: adaptive.VerificationStatusPassed, AllPassed: true,
				Receipts:             append([]adaptive.CheckReceipt(nil), st.CheckReceipts...),
				CandidateFingerprint: st.DiffRevision,
			}); err != nil {
				return nil, app.Failf("apply cached verification: %v", err)
			}
			run.Adaptive = &st
			run.UpdatedAt = a.Clock().UTC().Format("2006-01-02T15:04:05Z")
			if err := store.WriteRun(run); err != nil {
				return nil, app.Failf("%v", err)
			}
			if err := a.sdlcAdvanceStageFlowAfterVerification(store, &run, &st); err != nil {
				return nil, err
			}
			st = *run.Adaptive
		}
		// Keep verifying and assessing as distinct drive steps so assessors are
		// assigned only after supervisor receipts exist for this candidate.
		if st.Stage == adaptive.Assessing {
			a.Outf("run %s: verification passed for revision %s\n", runID, shortHex(st.DiffRevision))
			return nil, nil
		}
		a.Outf("run %s: %s after verification (%s)\n", runID, st.Stage, st.PendingReason)
		return nil, nil
	}
	p, roster, err := a.sdlcEnrollment()
	if err != nil {
		return nil, app.Failf("%v", err)
	}
	if p.MaxConcurrent < st.MaxConcurrent {
		st.MaxConcurrent = p.MaxConcurrent
	}
	if st.Role() == "" {
		a.Outf("run %s: %s (%s)\n", runID, st.Stage, st.Outcome)
		return nil, nil
	}
	if err := a.budgetGate(&run, p, budgetKind(st)); err != nil {
		if len(run.Adaptive.Assignments) > 0 {
			return nil, nil
		}
		return nil, err
	}
	st = *run.Adaptive
	if st.Stage == adaptive.Assessing && len(st.Assessments)+len(st.Assignments) >= st.Quorum {
		return nil, a.printPending(runID, st)
	}
	if st.Stage == adaptive.Specializing && st.ReviewSlotsNeeded() == 0 && len(st.Assignments) > 0 {
		return nil, a.printPending(runID, st)
	}
	if len(st.Assignments) >= st.MaxConcurrent || !st.ParallelReviews() && len(st.Assignments) > 0 {
		return nil, a.printPending(runID, st)
	}
	candidates, err := a.adaptiveCandidates(st, a.cliReach())
	if err != nil {
		return nil, app.Failf("%v", err)
	}
	if len(candidates) == 0 && st.PendingFocus != "" && st.LastHandoffBinding != "" && !st.HandoffFallbackUsed {
		delete(st.HandoffExcluded, st.LastHandoffBinding)
		st.HandoffFallbackUsed = true
		candidates, err = a.adaptiveCandidates(st, a.cliReach())
		if err != nil {
			return nil, app.Failf("%v", err)
		}
	}
	if len(candidates) == 0 {
		outcome := "no-eligible-" + st.Role()
		if st.PendingReason != "" {
			outcome = st.Role() + "-invocations-exhausted"
		}
		_ = a.recordDecision(store, ledger.Decision{RunID: runID, Kind: ledger.KindAgentSelection, Stage: st.Stage, Trigger: "assignment requested", Candidates: routingCandidates(roster, st, candidates), Outcome: outcome, Next: "pause run; inspect invocation errors", Detail: st.PendingReason})
		st.Pause(outcome)
		run.Adaptive = &st
		run.UpdatedAt = a.Clock().UTC().Format("2006-01-02T15:04:05Z")
		if err := store.WriteRun(run); err != nil {
			return nil, app.Failf("%v", err)
		}
		return nil, app.Failf("run %s paused: %s", runID, st.Outcome)
	}
	if st.Stage == adaptive.Assessing {
		needed := st.Quorum - len(st.Assessments) - len(st.Assignments)
		if enrollment.DistinctBindings(candidates) < needed {
			st.Pause("assessment-quorum-unavailable")
			run.Adaptive = &st
			if err := store.WriteRun(run); err != nil {
				return nil, app.Failf("%v", err)
			}
			return nil, app.Failf("run %s paused: assessment quorum unavailable", runID)
		}
	}
	choice, decision, err := a.chooseAssignment(ctx, run, st, store, roster, candidates)
	if err != nil {
		return nil, err
	}
	rule := p.Roles[st.Role()]
	assignment := adaptive.Assignment{InvocationID: a.newRunID(a.Clock()), AgentID: choice.Agent.ID, Binding: choice.Binding, Via: choice.Agent.Via, Runtime: choice.Agent.Runtime, Role: st.Role(), ReadOnly: !rule.Write || rule.ReadOnly || choice.Agent.ReadOnly, Isolated: rule.Isolated || choice.Agent.Isolated, ProjectWriteScopes: append([]string(nil), rule.WriteScopes...), AgentWriteScopes: append([]string(nil), choice.Agent.WriteScopes...)}
	assignment.Reason = choice.Agent.Rubric
	assignment.ToolPolicyFingerprint = choice.Agent.Tools.Fingerprint()
	assignment.RuntimeArgsFingerprint = choice.Agent.RuntimeArgsFingerprint()
	if roleRubric := choice.Agent.RoleRubrics[st.Role()]; roleRubric != "" {
		assignment.Reason = roleRubric
	}
	if st.PendingFocus != "" {
		focus := worker.BoundText(st.PendingFocus, worker.MaxHandoffFieldBytes)
		assignment.Objective = "handoff focus: " + focus
		if st.HandoffFallbackUsed {
			assignment.Reason = "no alternate agent is available; continue within your role if possible; " + assignment.Reason
		}
	}
	if run.StageFlow != nil {
		stage, ok := run.StageFlow.Stage()
		if !ok || stage.Work == nil {
			return nil, app.Failf("run %s has invalid current work stage", runID)
		}
		assignment.StageID = stage.ID
		if stage.Work.Objective != "" {
			if assignment.Objective != "" {
				assignment.Objective = stage.Work.Objective + "; " + assignment.Objective
			} else {
				assignment.Objective = stage.Work.Objective
			}
		}
	}
	if st.Stage == adaptive.Assessing || st.Stage == adaptive.Specializing && st.Role() != "research" {
		assignment.Revision = st.DiffRevision
	} else if st.Stage == adaptive.Implementing || st.Stage == adaptive.Specializing {
		assignment.Revision = st.PlanRevision
	}
	if err := st.Assign(assignment); err != nil {
		return nil, app.Failf("%v", err)
	}
	if err := a.reserveAssignment(&run, p, assignment, false); err != nil {
		st.AssignmentCount--
		delete(st.Assignments, assignment.InvocationID)
		run.Adaptive = &st
		if gateErr := a.budgetGate(&run, p, budgetKind(st)); gateErr != nil {
			return nil, gateErr
		}
		return nil, err
	}
	run.Adaptive = &st
	run.UpdatedAt = a.Clock().UTC().Format("2006-01-02T15:04:05Z")
	if err := store.WriteRun(run); err != nil {
		return nil, app.Failf("store assignment: %v", err)
	}
	decision.Invocation, decision.Choice, decision.Next = assignment.InvocationID, assignment.AgentID, "invoke "+assignment.AgentID
	decision.Runtime = assignment.Runtime
	if err := a.recordDecision(store, decision); err != nil {
		return nil, app.Failf("store decision: %v", err)
	}
	return &assignment, nil
}

func (a *App) printPending(runID string, st adaptive.State) error {
	for _, x := range st.Pending() {
		data, _ := json.Marshal(x)
		a.Outf("%s\n", data)
	}
	return nil
}

func routingCandidates(roster enrollment.Roster, st adaptive.State, eligible []enrollment.Candidate) []ledger.Candidate {
	offered := map[string]bool{}
	for _, c := range eligible {
		offered[c.Agent.ID] = true
	}
	out := make([]ledger.Candidate, 0, len(roster.Agents))
	for _, agent := range roster.Agents {
		reason := ""
		switch {
		case offered[agent.ID]:
		case agent.Disabled:
			reason = "disabled"
		case !agent.Ready():
			reason = "incomplete-binding"
		case !slices.Contains(agent.Roles, st.Role()):
			reason = "role-mismatch"
		case st.Excluded[agent.ID]:
			reason = "prior-failure"
		case st.ExcludedRuntimes[agent.Runtime]:
			reason = "runtime-excluded"
		default:
			reason = "policy-or-capability-ineligible"
		}
		out = append(out, ledger.Candidate{ID: agent.ID, Reason: reason})
	}
	return out
}

func (a *App) sdlcReportCmd() *cobra.Command {
	var invocation, agent, outcome, revision, artifactFile, focus, reason string
	var cost float64
	c := &cobra.Command{Use: "report <run-id>", Hidden: true, Short: "host integration: record the outcome of a next assignment", Args: cobra.ExactArgs(1),
		Long: `After a host integration executes the agent selected by sdlc next,
report the result using its invocation and agent IDs. This advances the run
to its next stage. Ordinary CLI users can use sdlc run or resume, which report
workers' outcomes automatically.`,
		RunE: func(_ *cobra.Command, args []string) error {
			if !app.RunIDPattern.MatchString(args[0]) {
				return app.Usagef("invalid run ID")
			}
			if err := hostMayNotForgeSupervisorOutcome(outcome); err != nil {
				return err
			}
			store := a.RunStore(args[0])
			run, err := store.ReadRun()
			if err != nil {
				return app.Failf("read run: %v", err)
			}
			if run.Adaptive == nil {
				return app.Failf("run %s has an unsupported run format", args[0])
			}
			if run.Adaptive.Stage == adaptive.Verifying {
				return app.Failf("run %s is in supervisor verification; hosts may not report check or integration results", args[0])
			}
			if run.Fanout != nil && run.Fanout.IntegrationPending {
				return app.Failf("run %s has supervisor integration pending; hosts may not forge the join result", args[0])
			}
			if run.Integration != nil && (run.Integration.Status == adaptive.IntegrationStatusPending || run.Integration.Status == adaptive.IntegrationStatusRepair) {
				return app.Failf("run %s has supervisor integration in progress; hosts may not forge the join result", args[0])
			}
			var artifact []byte
			artifactName := ""
			if outcome == "planned" || outcome == "changed" {
				if artifactFile == "" {
					return app.Usagef("--file is required for %s; revision is computed from its contents", outcome)
				}
				artifact, err = os.ReadFile(artifactFile)
				if err != nil {
					return app.Failf("read worker artifact: %v", err)
				}
				actual := textutil.SHA256Hex(artifact)
				if revision != "" && revision != actual {
					return app.Usagef("--revision does not match --file contents")
				}
				revision = actual
				if outcome == "planned" {
					artifactName = "plan.md"
				} else {
					artifactName = "patch.diff"
				}
			}
			return a.sdlcRecordResult(args[0], adaptive.Result{InvocationID: invocation, AgentID: agent, Outcome: outcome, Revision: revision, CostUSD: cost, Focus: focus, Reason: reason}, artifactName, artifact)
		}}
	c.Flags().StringVar(&invocation, "invocation", "", "independent invocation ID from sdlc next")
	c.Flags().StringVar(&agent, "agent", "", "enrolled agent ID from sdlc next")
	c.Flags().StringVar(&outcome, "outcome", "", "structured result: planned, changed, advice, answer, no-change, approved, changes-required, handoff, auth-failed, invocation-failed, failed, timed-out")
	c.Flags().StringVar(&focus, "focus", "", "required specialist focus for a handoff")
	c.Flags().StringVar(&reason, "reason", "", "required handoff reason")
	c.Flags().StringVar(&revision, "revision", "", "exact plan or diff content digest")
	c.Flags().StringVar(&artifactFile, "file", "", "plan or diff artifact for planned and changed outcomes")
	c.Flags().Float64Var(&cost, "cost-usd", 0, "estimated invocation cost in USD")
	_ = c.MarkFlagRequired("invocation")
	_ = c.MarkFlagRequired("agent")
	_ = c.MarkFlagRequired("outcome")
	return c
}

func (a *App) sdlcRecordResult(runID string, result adaptive.Result, artifactName string, artifact []byte) error {
	return a.sdlcRecordResultExtras(runID, result, artifactName, artifact, nil)
}

func (a *App) sdlcRecordResultExtras(runID string, result adaptive.Result, artifactName string, artifact []byte, extras map[string][]byte) error {
	store := a.RunStore(runID)
	return store.WithRunLock(func() error {
		return a.sdlcRecordResultLocked(runID, result, artifactName, artifact, extras, store)
	})
}

func (a *App) sdlcRecordResultLocked(runID string, result adaptive.Result, artifactName string, artifact []byte, extras map[string][]byte, store *ledger.Store) error {
	run, err := store.ReadRun()
	if err != nil {
		return app.Failf("read run: %v", err)
	}
	if run.Adaptive == nil {
		return app.Failf("run %s has an unsupported run format", runID)
	}
	st := *run.Adaptive
	previousStage := st.Stage
	completedAssignment := st.Assignments[result.InvocationID]
	if _, ok := st.Assignments[result.InvocationID]; !ok {
		for _, prior := range st.Assessments {
			if prior.InvocationID == result.InvocationID {
				a.Outf("run %s: duplicate review result for %s ignored\n", runID, result.InvocationID)
				return nil
			}
		}
		for _, prior := range st.SpecialistReviews {
			if prior.AgentID == result.AgentID && prior.Role != "" && result.Revision == prior.Revision {
				a.Outf("run %s: duplicate specialist result for %s ignored\n", runID, result.InvocationID)
				return nil
			}
		}
		staleCandidate := result.Revision != "" && result.Revision != st.DiffRevision && result.Revision != st.PlanRevision
		if !st.ParallelReviews() || staleCandidate {
			return a.sdlcIgnoreStaleReview(store, runID, &run, result, "review no longer pending for this candidate")
		}
		return app.Usagef("adaptive: result does not match a pending independent invocation")
	}
	st.TreeBudget = true
	if st.BudgetPhase != "" {
		previousStage = st.BudgetPhase
	}
	if result.Outcome == "changes-required" && len(artifact) > 0 {
		result.Reason = worker.BoundText(string(artifact), worker.MaxVerificationSummaryBytes)
	}
	if err := st.Apply(result); err != nil {
		return app.Usagef("%v", err)
	}
	newCandidate := result.Outcome == "changed" && st.DiffRevision != run.Adaptive.DiffRevision
	if previousStage == adaptive.Planning && result.Outcome != "invocation-failed" && result.Outcome != "auth-failed" && result.Outcome != "handoff" {
		run.PlanFeedback = ""
	}
	if run.OperatorGuidance != "" && operatorGuidanceConsumed(result.Outcome) {
		run.OperatorGuidance = ""
	}
	if err := a.completeBudget(&run, result.InvocationID, newCandidate, result.CostUSD); err != nil {
		return err
	}
	if artifactName != "" {
		if err := store.WriteArtifact(artifactName, artifact); err != nil {
			return app.Failf("store artifact: %v", err)
		}
	}
	for name, data := range extras {
		if err := store.WriteArtifact(name, data); err != nil {
			return app.Failf("store artifact %s: %v", name, err)
		}
	}
	if result.Outcome == "planned" {
		if checks, ok := extras[adaptive.ArtifactChecks]; ok {
			st.ChecksRevision = textutil.SHA256Hex(checks)
		} else if _, err := store.ReadArtifact(adaptive.ArtifactChecks); err != nil {
			raw := emptyChecksBytes()
			if err := store.WriteArtifact(adaptive.ArtifactChecks, raw); err != nil {
				return app.Failf("store artifact %s: %v", adaptive.ArtifactChecks, err)
			}
			st.ChecksRevision = textutil.SHA256Hex(raw)
		} else if raw, err := store.ReadArtifact(adaptive.ArtifactChecks); err == nil {
			st.ChecksRevision = textutil.SHA256Hex(raw)
		}
		if subtasks, ok := extras[adaptive.ArtifactSubtasks]; ok {
			st.SubtasksRevision = textutil.SHA256Hex(subtasks)
		} else if _, err := store.ReadArtifact(adaptive.ArtifactSubtasks); err != nil {
			raw := emptySubtasksBytes()
			if err := store.WriteArtifact(adaptive.ArtifactSubtasks, raw); err != nil {
				return app.Failf("store artifact %s: %v", adaptive.ArtifactSubtasks, err)
			}
			st.SubtasksRevision = textutil.SHA256Hex(raw)
		} else if raw, err := store.ReadArtifact(adaptive.ArtifactSubtasks); err == nil {
			st.SubtasksRevision = textutil.SHA256Hex(raw)
		}
		run.ApprovedPlanRevision = ""
		run.ApprovedChecksRevision = ""
		run.ApprovedSubtasksRevision = ""
		run.AuthorizedChecksRevision = ""
	}
	if run.StageFlow == nil && st.Stage != adaptive.Paused && (result.Outcome == "planned" || newCandidate) {
		kind := "plan"
		if result.Outcome == "changed" {
			kind = "diff"
		}
		st.PendingDecision = kind
		st.PendingPhase = st.Stage
		run.Adaptive = &st
		if err := store.WriteRun(run); err != nil {
			return app.Failf("store pending specialist decision: %v", err)
		}
		a.scheduleSpecialists(app.WithUsageRun(context.Background(), runID), run, &st, kind)
	}
	if (result.Outcome == "auth-failed" || result.Outcome == "invocation-failed") && st.Role() != "" {
		st.PendingReason = result.AgentID + ": " + result.Outcome
		if result.Reason != "" {
			st.PendingReason = result.AgentID + ": " + result.Reason
		}
		candidates, err := a.adaptiveCandidates(st, a.cliReach())
		if err != nil {
			return app.Failf("%v", err)
		}
		remaining := 1
		if st.Stage == adaptive.Assessing {
			remaining = st.Quorum - len(st.Assessments) - len(st.Assignments)
		}
		if enrollment.DistinctBindings(candidates) < remaining {
			st.Pause(st.Role() + "-invocations-exhausted")
		}
		if st.BudgetExhausted() {
			st.Pause(adaptive.OutcomeAssignmentBudgetExhausted)
		}
	}
	if run.StageFlow != nil {
		if route, ok := stageflowRouteAfterResult(previousStage, st.Stage, result.Outcome, st); ok {
			if err := a.advanceBudgetFlow(&run, &st, route); err != nil {
				return err
			}
		}

	}
	run.Adaptive = &st
	run.UpdatedAt = a.Clock().UTC().Format("2006-01-02T15:04:05Z")
	if err := store.WriteRun(run); err != nil {
		return app.Failf("store outcome: %v", err)
	}
	if st.Stage != adaptive.Done && st.Stage != adaptive.Paused {
		pol, perr := a.policy()
		if perr != nil {
			return perr
		}
		if err := a.budgetGate(&run, pol, budgetKind(st)); err != nil && !adaptive.BudgetPause(run.Adaptive.Outcome) {
			return err
		}
		st = *run.Adaptive
	}
	_ = a.recordDecision(store, ledger.Decision{RunID: runID, Kind: ledger.KindInvocationOutcome, Stage: previousStage, Invocation: result.InvocationID, Runtime: completedAssignment.Runtime, Trigger: result.AgentID, Choice: result.Outcome, Outcome: st.Stage, Next: st.PendingReason, Detail: result.Reason})
	if result.Outcome == "handoff" || result.Outcome == "invocation-failed" || result.Outcome == "auth-failed" {
		kind := ledger.KindRetry
		if result.Outcome == "handoff" {
			kind = "handoff"
		}
		_ = a.recordDecision(store, ledger.Decision{RunID: runID, Kind: kind, Stage: previousStage, Invocation: result.InvocationID, Runtime: completedAssignment.Runtime, Trigger: result.AgentID, Choice: result.Outcome, Outcome: st.Stage, Detail: result.Reason, Next: st.PendingReason})
	}
	if st.Stage != previousStage {
		_ = a.recordDecision(store, ledger.Decision{RunID: runID, Kind: ledger.KindStageTransition, Stage: previousStage, Invocation: result.InvocationID, Trigger: result.Outcome, Choice: st.Stage, Outcome: st.Outcome, Next: st.PendingReason})
	}
	a.Outf("run %s: %s", runID, st.Stage)
	if st.Outcome != "" {
		a.Outf(" (%s)", st.Outcome)
	}
	a.Outf("\n")
	return nil
}

func (a *App) chooseAssignment(ctx context.Context, run ledger.Run, st adaptive.State, store *ledger.Store, roster enrollment.Roster, candidates []enrollment.Candidate) (enrollment.Candidate, ledger.Decision, error) {
	runID := run.RunID
	choice := candidates[0]
	decision := ledger.Decision{RunID: runID, Kind: ledger.KindAgentSelection, Stage: st.Stage, Trigger: "assignment requested", Rubrics: enrollment.Rubrics(candidates, st.Role())}
	decision.Candidates = routingCandidates(roster, st, candidates)
	decision.Outcome = "single eligible binding"
	if len(candidates) > 1 {
		stop, err := a.budgetActivity(ctx, run, runID+"/agent-selection")
		if err != nil {
			return enrollment.Candidate{}, ledger.Decision{}, err
		}
		defer stop()
		router, err := a.sdlcRouter()
		if err != nil {
			return enrollment.Candidate{}, ledger.Decision{}, app.Failf("%v", err)
		}
		state := fmt.Sprintf("task kind: %s\ntask: %s\nrole: %s\nplan revision: %s\ndiff revision: %s\nhandoff focus: %s\nhandoff reason: %s", st.TaskKind, run.Task, st.Role(), st.PlanRevision, st.DiffRevision, st.PendingFocus, st.PendingReason)
		if st.Role() == "implementer" {
			state += "\n" + sdlcRepairContext(store, st)
		}
		rubrics := enrollment.Rubrics(candidates, st.Role())
		if run.StageFlow != nil {
			if stage, ok := run.StageFlow.Stage(); ok && stage.Work != nil {
				state += "\nstage objective: " + stage.Work.Objective
				if stage.Work.Focus != "" {
					state += "\nstage focus: " + stage.Work.Focus
				}
			}
		}
		result, err := router.Decide(ctx, "sdlc.agent-selection", state, route.CriteriaFromRubrics(rubrics))
		if err != nil {
			return enrollment.Candidate{}, ledger.Decision{}, app.Failf("route agent: %v", err)
		}
		decision.Confidence = &result.Decision.Confidence
		decision.Outcome = string(result.Decision.Decision)
		decision.Detail = result.Decision.Reason
		if !result.Available {
			decision.Outcome = "Jev unavailable; policy fallback"
		}
		if result.Decision.Decision == registry.Act || result.Decision.Decision == registry.Gather {
			for _, c := range candidates {
				if result.Decision.Chosen != nil && c.Agent.ID == *result.Decision.Chosen {
					choice = c
					break
				}
			}
		}
	}

	return choice, decision, nil
}
