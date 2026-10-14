package ledger

// Decision kinds saved in a run ledger.
const (
	KindStageTransition   = "stage-transition"
	KindAgentSelection    = "agent-selection"
	KindInvocationOutcome = "invocation-outcome"
	KindRetry             = "retry"
	KindSessionCompaction = "session-compaction"
	KindSessionRecovery   = "session-recovery"
	KindOperatorGuidance  = "operator-guidance"
	KindWorkflowSelection = "workflow-selection"
	KindPromptCache       = "prompt-cache"
)
