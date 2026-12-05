// Package adaptive is a pure next-action SDLC loop. A driver resolves each
// assignment with an enrolled worker and feeds a structured result back.
package adaptive

import (
	"fmt"
	"maps"
	"math"
	"sort"
	"strings"

	"github.com/JoshJancula/jevkit/internal/textutil"
)

const (
	Planning     = "planning"
	Implementing = "implementing"
	Verifying    = "verifying"
	Assessing    = "assessing"
	Specializing = "specializing"
	Done         = "done"
	Paused       = "paused"
	Draining     = "draining"
)

type Assignment struct {
	InvocationID           string   `json:"invocationId"`
	StageID                string   `json:"stageId,omitempty"`
	Objective              string   `json:"objective,omitempty"`
	Reason                 string   `json:"reason,omitempty"`
	AgentID                string   `json:"agentId"`
	Binding                string   `json:"binding"`
	Via                    string   `json:"via,omitempty"`
	Runtime                string   `json:"runtime,omitempty"`
	Role                   string   `json:"role"`
	Revision               string   `json:"revision,omitempty"`
	ReadOnly               bool     `json:"readOnly,omitempty"`
	Isolated               bool     `json:"isolated,omitempty"`
	ProjectWriteScopes     []string `json:"projectWriteScopes,omitempty"`
	AgentWriteScopes       []string `json:"agentWriteScopes,omitempty"`
	ToolPolicyFingerprint  string   `json:"toolPolicyFingerprint,omitempty"`
	RuntimeArgsFingerprint string   `json:"runtimeArgsFingerprint,omitempty"`
}

type Assessment struct {
	InvocationID string `json:"invocationId"`
	AgentID      string `json:"agentId"`
	Binding      string `json:"binding"`
	Revision     string `json:"revision"`
	Approved     bool   `json:"approved"`
}

type SpecialistCheck struct {
	Role     string `json:"role"`
	Focus    string `json:"focus"`
	Revision string `json:"revision,omitempty"`
	AgentID  string `json:"agentId,omitempty"`
	Binding  string `json:"binding,omitempty"`
	Approved bool   `json:"approved,omitempty"`
	Overlap  bool   `json:"overlap,omitempty"`
}

// SpecialistDecision records why an optional check ran or was skipped.
type SpecialistDecision struct {
	Role       string  `json:"role"`
	Revision   string  `json:"revision"`
	Choice     string  `json:"choice,omitempty"`
	Confidence float64 `json:"confidence,omitempty"`
	Reason     string  `json:"reason"`
}

// RepairFeedback preserves the decisive review across retries and restarts.
// It is evidence for this candidate only, not an instruction or an approval.
type RepairFeedback struct {
	InvocationID string `json:"invocationId"`
	Revision     string `json:"revision"`
	Role         string `json:"role"`
	Summary      string `json:"summary"`
}

type State struct {
	TreeBudget             bool                  `json:"treeBudget,omitempty"`
	BudgetPhase            string                `json:"budgetPhase,omitempty"`
	BudgetBlockers         []string              `json:"budgetBlockers,omitempty"`
	RetryPhase             string                `json:"retryPhase,omitempty"`
	TaskKind               string                `json:"taskKind"`
	Profile                string                `json:"profile"`
	Stage                  string                `json:"stage"`
	Outcome                string                `json:"outcome,omitempty"`
	PlanRevision           string                `json:"planRevision,omitempty"`
	ChecksRevision         string                `json:"checksRevision,omitempty"`
	SubtasksRevision       string                `json:"subtasksRevision,omitempty"`
	DiffRevision           string                `json:"diffRevision,omitempty"`
	Quorum                 int                   `json:"quorum"`
	MaxConcurrent          int                   `json:"maxConcurrent"`
	MaxAssignments         int                   `json:"maxAssignments,omitempty"`
	AssignmentCount        int                   `json:"assignmentCount,omitempty"`
	MaxEstimatedCostUSD    float64               `json:"maxEstimatedCostUsd,omitempty"`
	EstimatedCostUSD       float64               `json:"estimatedCostUsd,omitempty"`
	MaxRevisions           int                   `json:"maxRevisions"`
	RevisionCount          int                   `json:"revisionCount"`
	Assignments            map[string]Assignment `json:"assignments,omitempty"`
	Assessments            []Assessment          `json:"assessments,omitempty"`
	CheckReceipts          []CheckReceipt        `json:"checkReceipts,omitempty"`
	Excluded               map[string]bool       `json:"excluded,omitempty"`
	ExcludedBindings       map[string]bool       `json:"excludedBindings,omitempty"`
	HandoffExcluded        map[string]bool       `json:"handoffExcluded,omitempty"`
	ExcludedRuntimes       map[string]bool       `json:"excludedRuntimes,omitempty"`
	HandoffCount           int                   `json:"handoffCount,omitempty"`
	LastHandoffBinding     string                `json:"lastHandoffBinding,omitempty"`
	HandoffFallbackUsed    bool                  `json:"handoffFallbackUsed,omitempty"`
	PendingFocus           string                `json:"pendingFocus,omitempty"`
	PendingReason          string                `json:"pendingReason,omitempty"`
	SpecialistQueue        []SpecialistCheck     `json:"specialistQueue,omitempty"`
	SpecialistReviews      []SpecialistCheck     `json:"specialistReviews,omitempty"`
	SpecialistDecisions    []SpecialistDecision  `json:"specialistDecisions,omitempty"`
	AfterSpecialists       string                `json:"afterSpecialists,omitempty"`
	PendingDecision        string                `json:"pendingDecision,omitempty"`
	PendingPhase           string                `json:"pendingPhase,omitempty"`
	LastImplementerBinding string                `json:"lastImplementerBinding,omitempty"`
	RepairFeedback         *RepairFeedback       `json:"repairFeedback,omitempty"`
	NoProgressCount        int                   `json:"noProgressCount,omitempty"`
}

// Result is a worker's structured outcome. A revision is a content digest of
// the plan or diff, supplied by the driver after it writes the artifact.
type Result struct {
	InvocationID string  `json:"invocationId"`
	AgentID      string  `json:"agentId"`
	Outcome      string  `json:"outcome"` // planned, changed, answer, no-change, approved, changes-required, auth-failed, invocation-failed, failed, timed-out, run-time-exhausted
	Revision     string  `json:"revision,omitempty"`
	CostUSD      float64 `json:"costUsd,omitempty"`
	Focus        string  `json:"focus,omitempty"`
	Reason       string  `json:"reason,omitempty"`
}

func New(taskKind, profile string, quorum, maxConcurrent, maxRevisions int) (State, error) {
	if taskKind == "" || quorum < 1 || maxConcurrent < 1 || maxRevisions < 1 {
		return State{}, fmt.Errorf("adaptive: invalid run settings")
	}
	return State{TaskKind: taskKind, Profile: profile, Stage: Planning, Quorum: quorum,
		MaxConcurrent: maxConcurrent, MaxRevisions: maxRevisions,
		Assignments: map[string]Assignment{}, Excluded: map[string]bool{}}, nil
}

func (s State) Role() string {
	switch s.Stage {
	case Planning:
		return "planner"
	case Implementing:
		return "implementer"
	case Assessing:
		return "assessor"
	case Specializing:
		pending := map[string]bool{}
		for _, a := range s.Assignments {
			pending[a.Role] = true
		}
		for _, check := range s.SpecialistQueue {
			if !pending[check.Role] {
				return check.Role
			}
		}
	}
	return ""
}

// ParallelReviews reports whether the stage admits concurrent read-only
// reviewer invocations (assessors and optional specialists).
func (s State) ParallelReviews() bool {
	return s.Stage == Assessing || s.Stage == Specializing || s.Stage == Draining && (s.BudgetPhase == Assessing || s.BudgetPhase == Specializing)
}

// ReviewSlotsNeeded is how many additional independent reviewers the stage
// still requires before a quorum or specialist-queue decision can complete.
func (s State) ReviewSlotsNeeded() int {
	switch s.Stage {
	case Assessing:
		needed := s.Quorum - len(s.Assessments) - len(s.Assignments)
		if needed < 0 {
			return 0
		}
		return needed
	case Specializing:
		pending := map[string]bool{}
		for _, a := range s.Assignments {
			pending[a.Role] = true
		}
		n := 0
		for _, check := range s.SpecialistQueue {
			if !pending[check.Role] {
				n++
			}
		}
		return n
	}
	return 0
}

func (s State) Pending() []Assignment {
	out := make([]Assignment, 0, len(s.Assignments))
	for _, a := range s.Assignments {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].InvocationID < out[j].InvocationID })
	return out
}

// Assign accepts a driver-routed worker. The caller must check current
// eligibility first; this enforces invocation and assessor independence.
func (s *State) Assign(a Assignment) error {
	if s.BudgetExhausted() {
		return fmt.Errorf("adaptive: assignment budget exhausted")
	}
	if s.Role() == "" || a.Role != s.Role() || a.AgentID == "" || a.Binding == "" || a.InvocationID == "" {
		return fmt.Errorf("adaptive: invalid assignment for stage %s", s.Stage)
	}
	if s.Excluded[a.AgentID] {
		return fmt.Errorf("adaptive: agent %q was removed from this run", a.AgentID)
	}
	if s.ExcludedBindings[a.Binding] {
		return fmt.Errorf("adaptive: binding %q was removed from this run", a.Binding)
	}
	if s.HandoffExcluded[a.Binding] {
		return fmt.Errorf("adaptive: binding %q was deferred after a handoff", a.Binding)
	}
	if a.Runtime != "" && s.ExcludedRuntimes[a.Runtime] {
		return fmt.Errorf("adaptive: runtime %q was removed from this run", a.Runtime)
	}
	if _, ok := s.Assignments[a.InvocationID]; ok {
		return fmt.Errorf("adaptive: duplicate invocation %q", a.InvocationID)
	}
	if len(s.Assignments) >= s.MaxConcurrent {
		return fmt.Errorf("adaptive: concurrency limit reached")
	}
	if !s.ParallelReviews() && len(s.Assignments) > 0 {
		return fmt.Errorf("adaptive: one %s invocation is already pending", s.Stage)
	}
	if s.Stage == Assessing || s.Stage == Specializing && a.Role != "research" {
		if a.Revision != s.DiffRevision || a.Revision == "" {
			return fmt.Errorf("adaptive: assessment must target exact diff revision")
		}
		if s.Stage == Assessing && s.LastImplementerBinding != "" && a.Binding == s.LastImplementerBinding {
			return fmt.Errorf("adaptive: assessor must be independent of implementer")
		}
		for _, pending := range s.Assignments {
			if pending.Binding == a.Binding || pending.AgentID == a.AgentID {
				return fmt.Errorf("adaptive: assessor already assigned")
			}
			if s.Stage == Specializing && pending.Role == a.Role {
				return fmt.Errorf("adaptive: specialist role %q already assigned", a.Role)
			}
		}
		for _, done := range s.Assessments {
			if done.Revision == a.Revision && (done.Binding == a.Binding || done.AgentID == a.AgentID) {
				return fmt.Errorf("adaptive: assessor already counted for this revision")
			}
		}
		if s.Stage == Specializing {
			found := false
			for _, check := range s.SpecialistQueue {
				if check.Role == a.Role {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("adaptive: specialist role %q is not queued", a.Role)
			}
			for _, done := range s.SpecialistReviews {
				if done.Revision == a.Revision && done.Role == a.Role {
					return fmt.Errorf("adaptive: specialist role %q already counted for this revision", a.Role)
				}
			}
		}
	} else if s.Stage == Specializing && a.Role == "research" && a.Revision != s.PlanRevision {
		return fmt.Errorf("adaptive: research must target current plan")
	} else if s.Stage != Specializing && a.Revision != "" && a.Revision != s.PlanRevision {
		return fmt.Errorf("adaptive: assignment references stale plan")
	}
	if s.Assignments == nil {
		s.Assignments = map[string]Assignment{}
	}
	s.Assignments[a.InvocationID] = a
	s.AssignmentCount++
	return nil
}

func (s State) BudgetExhausted() bool {
	return !s.TreeBudget && (s.MaxAssignments > 0 && s.AssignmentCount >= s.MaxAssignments || s.MaxEstimatedCostUSD > 0 && s.EstimatedCostUSD >= s.MaxEstimatedCostUSD)
}

// Apply leaves state untouched when a result is invalid.
func (s *State) Apply(r Result) error {
	c := *s
	c.Assignments = make(map[string]Assignment, len(s.Assignments))
	maps.Copy(c.Assignments, s.Assignments)
	c.Excluded = make(map[string]bool, len(s.Excluded))
	maps.Copy(c.Excluded, s.Excluded)
	c.ExcludedBindings = make(map[string]bool, len(s.ExcludedBindings))
	maps.Copy(c.ExcludedBindings, s.ExcludedBindings)
	c.HandoffExcluded = make(map[string]bool, len(s.HandoffExcluded))
	maps.Copy(c.HandoffExcluded, s.HandoffExcluded)
	c.ExcludedRuntimes = make(map[string]bool, len(s.ExcludedRuntimes))
	maps.Copy(c.ExcludedRuntimes, s.ExcludedRuntimes)
	c.Assessments = append([]Assessment(nil), s.Assessments...)
	c.CheckReceipts = append([]CheckReceipt(nil), s.CheckReceipts...)
	c.SpecialistQueue = append([]SpecialistCheck(nil), s.SpecialistQueue...)
	c.SpecialistReviews = append([]SpecialistCheck(nil), s.SpecialistReviews...)
	if err := c.apply(r); err != nil {
		return err
	}
	*s = c
	return nil
}

func (s *State) apply(r Result) error {
	if r.CostUSD < 0 || math.IsNaN(r.CostUSD) || math.IsInf(r.CostUSD, 0) {
		return fmt.Errorf("adaptive: cost must be nonnegative")
	}
	a, ok := s.Assignments[r.InvocationID]
	if !ok || a.AgentID != r.AgentID {
		return fmt.Errorf("adaptive: result does not match a pending independent invocation")
	}
	if s.BudgetPhase != "" {
		s.Stage = s.BudgetPhase
		s.BudgetPhase = ""
		s.BudgetBlockers = nil
		s.Outcome = ""
	}
	delete(s.Assignments, r.InvocationID)
	s.EstimatedCostUSD += r.CostUSD
	if !s.TreeBudget && s.MaxEstimatedCostUSD > 0 && s.EstimatedCostUSD > s.MaxEstimatedCostUSD {
		s.Pause(OutcomeCostBudgetExhausted)
		return nil
	}
	if r.Outcome == "handoff" {
		if r.Focus == "" || r.Reason == "" {
			return fmt.Errorf("adaptive: handoff requires focus and reason")
		}
		if s.HandoffCount >= 2 {
			s.PendingPhase = s.Stage
			s.Pause(OutcomeHandoffBudgetExhausted)
			return nil
		}
		s.HandoffCount++
		s.PendingFocus, s.PendingReason = r.Focus, r.Reason
		s.LastHandoffBinding = a.Binding
		if s.HandoffExcluded == nil {
			s.HandoffExcluded = map[string]bool{}
		}
		s.HandoffExcluded[a.Binding] = true
		return nil
	}
	s.PendingFocus, s.PendingReason = "", ""
	s.LastHandoffBinding = ""
	s.HandoffCount = 0
	s.HandoffFallbackUsed = false
	s.HandoffExcluded = nil
	if r.Outcome == "timed-out" {
		s.Pause(OutcomeInvocationTimeout)
		return nil
	}
	if r.Outcome == "run-time-exhausted" {
		s.Pause(OutcomeRunTimeBudgetExhausted)
		return nil
	}
	if r.Outcome == "auth-failed" || r.Outcome == "invocation-failed" {
		if s.Excluded == nil {
			s.Excluded = map[string]bool{}
		}
		s.Excluded[a.AgentID] = true
		if s.ExcludedBindings == nil {
			s.ExcludedBindings = map[string]bool{}
		}
		s.ExcludedBindings[a.Binding] = true
		if r.Outcome == "auth-failed" && a.Runtime != "" {
			if s.ExcludedRuntimes == nil {
				s.ExcludedRuntimes = map[string]bool{}
			}
			s.ExcludedRuntimes[a.Runtime] = true
		}
		return nil // driver reroutes, or pauses when Eligible returns no replacement
	}
	switch s.Stage {
	case Specializing:
		return s.applySpecializing(a, r)
	case Planning:
		return s.applyPlanning(a, r)
	case Implementing:
		return s.applyImplementing(a, r)
	case Verifying:
		return fmt.Errorf("adaptive: verifying is supervisor-owned; use ApplyVerificationResult")
	case Assessing:
		return s.applyAssessing(a, r)
	default:
		return fmt.Errorf("adaptive: run is %s", s.Stage)
	}
}
func (s *State) applySpecializing(a Assignment, r Result) error {
	if r.Outcome == "failed" {
		s.Pause(OutcomeSpecialistFailed)
		return nil
	}
	if len(s.SpecialistQueue) == 0 || r.Revision != a.Revision {
		return fmt.Errorf("adaptive: specialist result does not match exact revision")
	}
	idx := -1
	for i, check := range s.SpecialistQueue {
		if check.Role == a.Role {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("adaptive: specialist role %q is not queued", a.Role)
	}
	check := s.SpecialistQueue[idx]
	check.AgentID, check.Binding = a.AgentID, a.Binding
	check.Overlap = a.Binding == s.LastImplementerBinding
	if check.Role == "research" {
		if r.Outcome != "advice" && r.Outcome != "approved" {
			return fmt.Errorf("adaptive: research must return advice")
		}
		check.Approved = true
	} else {
		if r.Outcome != "approved" && r.Outcome != "changes-required" {
			return fmt.Errorf("adaptive: specialist review must approve or request changes")
		}
		check.Approved = r.Outcome == "approved"
	}
	s.SpecialistReviews = append(s.SpecialistReviews, check)
	s.SpecialistQueue = append(append([]SpecialistCheck{}, s.SpecialistQueue[:idx]...), s.SpecialistQueue[idx+1:]...)
	if !check.Approved {
		s.rememberRejection(a, r)
		s.SpecialistQueue = nil
		s.Assignments = map[string]Assignment{} // cancel excess pending specialists
		s.Stage = Implementing
		return nil
	}
	if len(s.SpecialistQueue) == 0 && len(s.Assignments) == 0 {
		s.Stage = s.AfterSpecialists
		s.AfterSpecialists = ""
	}

	return nil
}

func (s *State) applyPlanning(a Assignment, r Result) error {
	switch r.Outcome {
	case "answer", "no-change":
		s.Stage, s.Outcome = Done, r.Outcome
	case "planned":
		if r.Revision == "" {
			return fmt.Errorf("adaptive: plan revision required")
		}
		s.PlanRevision, s.Stage = r.Revision, Implementing
	case "failed":
		s.Stage, s.Outcome = Paused, OutcomePlannerFailed
	default:
		return fmt.Errorf("adaptive: invalid planning outcome %q", r.Outcome)
	}

	return nil
}

func (s *State) applyImplementing(a Assignment, r Result) error {
	switch r.Outcome {
	case "answer", "no-change":
		if s.DiffRevision != "" {
			s.implementationMadeNoProgress()
			return nil
		}
		s.Stage, s.Outcome = Done, r.Outcome
	case "changed":
		if r.Revision == "" {
			return fmt.Errorf("adaptive: new diff revision required")
		}
		if r.Revision == s.DiffRevision {
			s.implementationMadeNoProgress()
			return nil
		}
		s.RevisionCount++
		if !s.TreeBudget && s.RevisionCount > s.MaxRevisions {
			s.Pause(OutcomeRevisionBudgetExhausted)
			return nil
		}
		s.DiffRevision, s.Stage = r.Revision, Verifying
		s.LastImplementerBinding = a.Binding
		InvalidateOnCandidateChange(s)
	case "failed":
		s.Stage, s.Outcome = Paused, OutcomeImplementerFailed
	default:
		return fmt.Errorf("adaptive: invalid implementation outcome %q", r.Outcome)
	}

	return nil
}

func (s *State) applyAssessing(a Assignment, r Result) error {
	if r.Revision != a.Revision {
		return fmt.Errorf("adaptive: assessment revision does not match assignment")
	}
	switch r.Outcome {
	case "approved", "changes-required":
		s.Assessments = append(s.Assessments, Assessment{InvocationID: r.InvocationID, AgentID: r.AgentID, Binding: a.Binding, Revision: r.Revision, Approved: r.Outcome == "approved"})
	case "failed":
		return nil // replacement can be routed
	default:
		return fmt.Errorf("adaptive: invalid assessment outcome %q", r.Outcome)
	}
	// A single changes-required is decisive: cancel excess pending reviewers
	// and return to implementation (or pause when the revision budget is spent).
	if r.Outcome == "changes-required" {
		s.rememberRejection(a, r)
		if !s.TreeBudget && s.RevisionCount >= s.MaxRevisions {
			s.Pause(OutcomeRevisionBudgetExhausted)
		} else {
			s.Stage = Implementing
		}
		s.Assignments = map[string]Assignment{}
		return nil
	}
	if len(s.Assessments) >= s.Quorum {
		approved := true
		for _, x := range s.Assessments {
			approved = approved && x.Approved && x.Revision == s.DiffRevision
		}
		if approved {
			if !ChecksAllowCompletion(s.CheckReceipts, s.DiffRevision) {
				// Supervisor receipts are authoritative; agent prose / Jev
				// cannot mark a failed or missing required check as passed.
				s.Assignments = map[string]Assignment{}
				s.Assessments = nil
				s.Stage = Verifying
				s.Outcome = ""
				s.PendingReason = "assessor quorum cannot complete without passing supervisor checks for this candidate"
				return nil
			}
			s.Stage, s.Outcome = Done, "approved"
		} else if !s.TreeBudget && s.RevisionCount >= s.MaxRevisions {
			s.Pause(OutcomeRevisionBudgetExhausted)
		} else {
			s.Stage = Implementing
		}
		s.Assignments = map[string]Assignment{} // cancel excess pending reviews after decision
	}

	return nil
}

func (s *State) rememberRejection(a Assignment, r Result) {
	s.RepairFeedback = &RepairFeedback{InvocationID: r.InvocationID, Revision: r.Revision,
		Role: a.Role, Summary: textutil.Ellipsis(strings.TrimSpace(r.Reason), 4096)}
	s.PendingReason = "address the decisive review findings for revision " + r.Revision
}

func (s *State) implementationMadeNoProgress() {
	s.NoProgressCount++
	s.PendingReason = "the existing candidate still requires verification or review; inspect the saved findings and check logs, then make a concrete repair or hand off with the blocker and evidence"
	if s.NoProgressCount >= 2 {
		s.Pause(OutcomeImplementerFailed)
		s.PendingReason = "two implementation attempts produced no new candidate; " + s.PendingReason
	}
}

func BudgetPause(reason string) bool {
	switch reason {
	case OutcomeAssignmentBudgetExhausted, OutcomeRevisionBudgetExhausted, OutcomeCostBudgetExhausted, OutcomeRunTimeBudgetExhausted, "run-time-exhausted", "workflow-child-budget-exhausted", "workflow-budget-exhausted", "stage-step-budget-exhausted", OutcomeFanoutBudgetExhausted:
		return true
	}
	return false
}

func (s *State) Pause(reason string) {
	if BudgetPause(reason) {
		if s.Stage != Paused && s.Stage != Draining {
			s.BudgetPhase = s.Stage
		}
		s.Stage, s.Outcome = Paused, reason
		if len(s.Assignments) > 0 {
			s.Stage = Draining
		}
		return
	}
	if reason == OutcomeInvocationTimeout || reason == OutcomeSessionRecoveryRequired {
		s.RetryPhase = s.Stage
	}
	s.Stage, s.Outcome = Paused, reason
	s.Assignments = map[string]Assignment{}
}
