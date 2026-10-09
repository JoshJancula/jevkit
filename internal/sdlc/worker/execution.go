// Package worker invokes enrolled CLI agents and parses their structured reply.
package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/JoshJancula/jevkit/internal/textutil"

	"github.com/JoshJancula/jevkit/internal/agents"
	"github.com/JoshJancula/jevkit/internal/sdlc/enrollment"
	securityconfig "github.com/JoshJancula/jevkit/internal/security/config"
)

func preflight(req Request) error {
	if req.Agent.Via != enrollment.Runtime || req.Agent.Runtime != req.Assignment.Runtime {
		return fmt.Errorf("worker: assignment is not a matching CLI runtime")
	}
	if req.Assignment.ToolPolicyFingerprint != req.Agent.Tools.Fingerprint() {
		return fmt.Errorf("worker: agent tool settings changed after assignment")
	}
	if req.Assignment.RuntimeArgsFingerprint != req.Agent.RuntimeArgsFingerprint() {
		return fmt.Errorf("worker: agent runtimeArgs changed after assignment")
	}
	if req.Assignment.Isolated || len(req.Assignment.AgentWriteScopes)+len(req.Assignment.ProjectWriteScopes) > 0 {
		return fmt.Errorf("worker: requested isolation or write scopes cannot be enforced by CLI adapter")
	}
	if !req.Yolo && os.Getenv("JEVKIT_YOLO") != "1" {
		workspace := req.Workspace
		if workspace == "" {
			workspace = req.WorkDir
		}
		guard := securityconfig.Guard{Workspace: workspace, AllowRead: req.AllowRead}
		if violation, ok := guard.CheckWorkDir(req.WorkDir); !ok {
			return &InvocationFailure{Err: fmt.Errorf("worker: sandbox: %s", violation)}
		}
		if violation, ok := guard.Check(req.Task); !ok {
			return &InvocationFailure{Err: fmt.Errorf("worker: sandbox: %s", violation)}
		}
	}
	return nil
}
func stageReviewArtifact(req *Request) (func(), error) {
	if req.Agent.Runtime == "opencode" && req.DiffPath != "" {
		artifact, err := os.CreateTemp(req.WorkDir, ".jevkit-review-*.diff")
		if err != nil {
			return nil, fmt.Errorf("worker: stage OpenCode review artifact: %w", err)
		}
		cleanup := func() { _ = os.Remove(artifact.Name()) }
		if _, err := artifact.WriteString(req.Diff); err != nil {
			_ = artifact.Close()
			cleanup()
			return nil, fmt.Errorf("worker: write OpenCode review artifact: %w", err)
		}
		if err := artifact.Close(); err != nil {
			cleanup()
			return nil, fmt.Errorf("worker: close OpenCode review artifact: %w", err)
		}
		req.DiffPath = artifact.Name()
		return cleanup, nil
	}
	return func() {}, nil
}
func installIntegration(req Request) error {
	if req.JevkitHooks || req.JevkitMCP {
		adapter := agents.Lookup(req.Agent.Runtime)
		if adapter == nil {
			return fmt.Errorf("worker: no Jevkit integration adapter for %s", req.Agent.Runtime)
		}
		hookInstallMu.Lock()
		_, err := agents.InstallAgentComponents(adapter, agents.InstallOptions{WorkDir: req.WorkDir, Scope: "project", Binary: req.JevkitBinary}, agents.Components{Hooks: req.JevkitHooks, MCP: req.JevkitMCP})
		hookInstallMu.Unlock()
		if err != nil {
			return fmt.Errorf("worker: install Jevkit integration: %w", err)
		}
	}
	return nil
}
func buildEnv(req Request) []string {
	var env []string
	if req.Yolo || req.SecurityPolicy != "" || req.SDLCRunID != "" || req.JevkitCompaction != nil || req.PromptCache != nil {
		env = os.Environ()
		if req.Yolo {
			env = append(env, "JEVKIT_YOLO=1")
		}
		if req.SecurityPolicy != "" {
			env = append(env, "JEVKIT_SECURITY_POLICY="+req.SecurityPolicy)
		}
		if req.SDLCRunID != "" {
			env = append(env, "JEVKIT_SDLC_RUN_ID="+req.SDLCRunID)
		}
		if req.JevkitCompaction != nil {
			value := "0"
			if *req.JevkitCompaction {
				value = "1"
			}
			env = append(env, "JEVKIT_COMPACT="+value)
			hooks := "0"
			if req.JevkitHooks {
				hooks = "1"
			}
			env = append(env, "JEVKIT_SDLC_HOOKS="+hooks)
		}
		if req.Agent.Runtime == "claude" && req.PromptCache != nil {
			disable := "1"
			if *req.PromptCache {
				disable = "0"
			}
			env = append(env, "DISABLE_PROMPT_CACHING="+disable)
		}
	}
	return env
}

type execution struct {
	ctx            context.Context
	req            Request
	snapshot       *workspaceSnapshot
	before         string
	stdout, stderr *captureBuffer
	resultPath     string
	layout         PromptLayout
	toolCalls      *toolCallCounter
	partialUsage   func() Reply
}

func (e *execution) extractReply() (Reply, error) {
	ctx, req := e.ctx, e.req
	snapshot, before := e.snapshot, e.before
	stdout, stderr := e.stdout, e.stderr
	resultPath, layout, toolCalls := e.resultPath, e.layout, e.toolCalls
	partialUsage := e.partialUsage
	var err error
	events := decodeStreamEvents(stdout.Bytes())
	raw := stdout.Bytes()
	if resultPath != "" {
		raw, err = os.ReadFile(resultPath)
		if err != nil {
			return partialUsage(), retryableIfUnchanged(ctx, snapshot, before, fmt.Errorf("worker: read Codex result: %w", err))
		}
	}
	var cursorSessionID string
	var cursorInput, cursorOutput *int64
	if req.Agent.Runtime == "cursor" {
		var found bool
		raw, cursorSessionID, cursorInput, cursorOutput, found = cursorResultEvents(events)
		if !found {
			return partialUsage(), retryableIfUnchanged(ctx, snapshot, before, fmt.Errorf("worker: Cursor stream ended without a final result; inspect the saved stdout and stderr logs"))
		}
	}
	compactCompleted := false
	var compactSessionID string
	var compactInput, compactOutput *int64
	if req.Agent.Runtime == "claude" && (req.Compact || req.LogDir != "" || req.LiveOutput != nil) {
		for _, event := range events {
			if event.Type == "system" && event.Subtype == "compact_boundary" {
				compactCompleted = true
			}
			if event.Type == "result" {
				raw = []byte(event.ResultText())
				compactSessionID = event.SessionID
				if event.inputTokens() > 0 || event.outputTokens() > 0 {
					compactInput, compactOutput = new(event.inputTokens()), new(event.outputTokens())
				}
			}
		}
		if req.Compact && !compactCompleted {
			return partialUsage(), fmt.Errorf("worker: Claude /compact did not confirm completion: %s", textutil.Truncate(stderr.String()+" "+stdout.String(), 500))
		}
	}
	if req.Agent.Runtime == "opencode" && req.CaptureSession {
		var content strings.Builder
		for _, event := range events {
			if event.Part.Type == "text" {
				content.WriteString(event.Part.Text)
			}
		}
		if content.Len() > 0 {
			raw = []byte(content.String())
		} else {
			return partialUsage(), retryableIfUnchanged(ctx, snapshot, before, fmt.Errorf("worker: OpenCode returned no text reply; inspect saved stdout and stderr logs: %s", textutil.Truncate(stderr.String(), 250)))
		}
	}
	var sessionID string
	var inputTokens, outputTokens *int64
	if req.Agent.Runtime == "antigravity" {
		for _, event := range events {
			if event.ConversationID != "" {
				sessionID = event.ConversationID
			}
			if event.Event == "result" {
				var result streamResult
				if json.Unmarshal(event.Result, &result) != nil {
					continue
				}
				if result.ConversationID != "" {
					sessionID = result.ConversationID
				}
				if result.Status != "SUCCESS" {
					return partialUsage(), fmt.Errorf("worker: Antigravity result status %s", result.Status)
				}
				raw = []byte(result.Response)
				if result.Usage != nil {
					inputTokens, outputTokens = new(derefOrZero(result.Usage.Input)), new(derefOrZero(result.Usage.Output))
				}
			}
		}
	}
	if req.CaptureSession {
		if len(events) == 1 && json.Valid(stdout.Bytes()) {
			envelope := events[0]
			sessionID = envelope.SessionID
			if len(envelope.Result) > 0 && req.Agent.Runtime == "claude" {
				var message string
				if json.Unmarshal(envelope.Result, &message) == nil {
					raw = []byte(message)
				}
			}
			if envelope.inputTokens() > 0 || envelope.outputTokens() > 0 {
				inputTokens, outputTokens = new(envelope.inputTokens()), new(envelope.outputTokens())
			}
		}
		if req.Agent.Runtime == "codex" {
			for _, event := range events {
				if event.Type == "thread.started" {
					sessionID = event.ThreadID
				}
				if event.Type == "turn.completed" {
					inputTokens, outputTokens = new(event.inputTokens()), new(event.outputTokens())
				}
			}
		}
		if req.Agent.Runtime == "opencode" {
			for _, event := range events {
				if event.OpenCodeSessionID != "" {
					sessionID = event.OpenCodeSessionID
				}
				if event.Part.Tokens != nil && (event.Part.Tokens.Input > 0 || event.Part.Tokens.Output > 0) {
					inputTokens, outputTokens = &event.Part.Tokens.Input, &event.Part.Tokens.Output
				}
			}
		}
	}
	if compactSessionID != "" {
		sessionID = compactSessionID
	}
	if cursorSessionID != "" {
		sessionID = cursorSessionID
	}
	if cursorInput != nil {
		inputTokens, outputTokens = cursorInput, cursorOutput
	}
	if compactInput != nil {
		inputTokens, outputTokens = compactInput, compactOutput
	}
	reply, err := ParseReply(raw)
	if err != nil {
		return partialUsage(), retryableIfUnchanged(ctx, snapshot, before, err)
	}
	if !allowedOutcome(req.Assignment.Role, reply.Outcome) {
		return partialUsage(), retryableIfUnchanged(ctx, snapshot, before, fmt.Errorf("worker: %s reply outcome %q is not allowed; expected %s", req.Assignment.Role, reply.Outcome, strings.Join(allowedOutcomes(req.Assignment.Role), ", ")))
	}
	if req.Assignment.Role == "planner" {
		if err := validatePlannerReply(reply); err != nil {
			return partialUsage(), retryableIfUnchanged(ctx, snapshot, before, err)
		}
		reply = normalizePlannerReply(reply)
	}
	reply.SessionID, reply.InputTokens, reply.OutputTokens = sessionID, inputTokens, outputTokens
	reply.ToolCalls = toolCalls.result()
	measured := usageFromEvents(req.Agent.Runtime, events)
	if req.Agent.Runtime == "opencode" && measured.InputTokens != nil {
		reply.InputTokens, reply.OutputTokens = measured.InputTokens, measured.OutputTokens
	}
	if measured.CostReported && !reply.CostReported {
		reply.CostUSD, reply.CostReported = measured.CostUSD, true
	}
	applyMeasuredCache(&reply, measured)
	reply = withPromptLayout(reply, layout)
	reply.CompactCompleted = compactCompleted
	return reply, nil
}
func (e *execution) validateWorkspaceOutcome(reply Reply) (Reply, error) {
	ctx, req, snapshot, before := e.ctx, e.req, e.snapshot, e.before
	after, err := snapshot.capture(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return Reply{}, ctx.Err()
		}
		return Reply{}, err
	}
	if req.Assignment.Role != "implementer" && before != after {
		if req.Assignment.Role != "assessor" {
			return Reply{}, fmt.Errorf("worker: non-implementer workspace drift")
		}
		reply.WorkspaceDrift, reply.DriftTruncated, err = snapshot.changedPaths(ctx, before, after)
		if err != nil {
			return Reply{}, err
		}
	}
	if reply.Outcome == "changed" {
		if before == after {
			return Reply{}, fmt.Errorf("worker: changed outcome has no workspace diff")
		}
		reply.Content, err = snapshot.report(ctx, before, after)
		if err != nil {
			return Reply{}, err
		}
	} else if req.Assignment.Role == "implementer" && before != after {
		return Reply{}, fmt.Errorf("worker: workspace changed without a changed outcome")
	}
	if reply.Outcome == "handoff" && before != after {
		return Reply{}, fmt.Errorf("worker: handoff changed the workspace")
	}
	return reply, nil
}
