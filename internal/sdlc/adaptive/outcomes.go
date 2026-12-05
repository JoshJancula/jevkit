package adaptive

// Durable pause outcomes shared by state transitions and CLI recovery.
const (
	OutcomePlanApprovalRequired         = "plan-approval-required"
	OutcomeChildPlanApprovalRequired    = "child-plan-approval-required"
	OutcomeCommandAuthorizationRequired = "command-authorization-required"
	OutcomeInvocationTimeout            = "invocation-timeout"
	OutcomeSessionRecoveryRequired      = "session-recovery-required"
	OutcomeInjectionReviewRequired      = "injection-review-required"
	OutcomeAutomaticChildPaused         = "automatic-child-paused"
	OutcomeReviewWorkspaceDrift         = "review-workspace-drift"
	OutcomeReviewRecoveryInvalid        = "review-recovery-invalid"
	OutcomeHandoffBudgetExhausted       = "handoff-budget-exhausted"
	OutcomeRunTimeBudgetExhausted       = "run-time-budget-exhausted"
	OutcomeRevisionBudgetExhausted      = "revision-budget-exhausted"
	OutcomeCostBudgetExhausted          = "cost-budget-exhausted"
	OutcomeAssignmentBudgetExhausted    = "assignment-budget-exhausted"
	OutcomePlannerFailed                = "planner-failed"
	OutcomeImplementerFailed            = "implementer-failed"
	OutcomeSpecialistFailed             = "specialist-failed"
	OutcomeFanoutBudgetExhausted        = "fanout-budget-exhausted"
	OutcomeFanoutSubtaskFailed          = "fanout-subtask-failed"
)
