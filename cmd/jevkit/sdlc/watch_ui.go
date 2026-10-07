package sdlc

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/JoshJancula/jevkit/cmd/jevkit/app"
	"github.com/JoshJancula/jevkit/internal/sdlc/adaptive"
	"github.com/JoshJancula/jevkit/internal/sdlc/ledger"
	"github.com/JoshJancula/jevkit/internal/sdlc/worker"
)

type watchTTYState struct {
	selected, scroll, detailScroll, unknownInput, unknownOutput int
	details, logs, all, toolView, help                          bool
	paused, canRetry, canExtend, driving, frozen                bool
	focusInvocation                                             string
	cause                                                       string
	// retryAction says what r does for this pause ("retry the implementer
	// with the verification failures"); composing/draft hold the guidance
	// text box opened with g.
	retryAction               string
	composing                 bool
	draft                     string
	inputTokens, outputTokens int64
	cost                      *float64
}

type watchAgent struct {
	meta        worker.LogMeta
	dir         string
	workDir     string
	role        string
	active      bool
	current     string
	recent      []string
	history     []watchHistory
	output      []string
	detailTitle string
	detail      []string
	toolTitle   string
	toolDetail  []string
}

type watchHistory struct {
	key         string
	started     bool
	label       string
	detailTitle string
	detail      []string
}

// sdlcTTYView produces one bounded frame. Every visible line is clipped before
// the terminal enters raw mode's CR/LF behavior, so a long log cannot move the
// cursor into the next pane or push the controls off screen.

func (a *App) sdlcTTYView(runs []ledger.Run, decisions []ledger.Decision, state watchTTYState, width, height int) string {
	if width < 32 {
		width = 32
	}
	if height < 8 {
		height = 8
	}
	width = min(width, 180)
	var lines []string
	if len(runs) == 0 {
		return ttyFrame([]string{"SDLC run unavailable"}, width, height)
	}
	root := runs[0]
	lines = a.watchHeader(runs, state, width)
	// Reserve space for the outcome, navigation, and controls before sizing the
	// agent pane. A short terminal must still explain a pause and how to recover.
	bottom, decisionRows := a.watchBottom(root, decisions, state, width, height)
	// At small heights, omit secondary information before sacrificing the agent
	// or the pause message. The final line is always the controls.
	if decisionRows > 0 && len(lines)+len(bottom)+5 > height-1 {
		bottom = bottom[decisionRows:]
	}
	if len(lines)+len(bottom)+5 > height-1 && len(lines) > 2 {
		lines = lines[:len(lines)-1]
	}
	available := max(3, height-1-len(lines)-len(bottom)-1)

	lines = append(lines, a.watchAgentPane(runs, state, width, available)...)
	lines = append(lines, "")
	lines = append(lines, bottom...)
	if state.paused && len(lines) > height-1 {
		// Keep recovery instructions visible even in a short terminal.
		essential := []string{lines[0]}
		for _, line := range bottom {
			if strings.HasPrefix(line, "PAUSED  ") || strings.HasPrefix(line, "FIX  ") || strings.HasPrefix(line, "NEXT  ") || strings.HasPrefix(line, "GUIDANCE  ") {
				essential = append(essential, line)
			}
		}
		essential = append(essential, bottom[len(bottom)-1])
		lines = essential
	}
	frame := ttyFrame(lines, width, height)
	if a.ColorEnabled(a.Stdout) {
		var styled []string
		for line := range strings.SplitSeq(frame, "\r\n") {
			styled = append(styled, ttyStyleLine(line))
		}
		frame = strings.Join(styled, "\r\n")
	}
	return frame
}

func watchControls(state watchTTYState, width int) string {
	narrow := width < 65
	switch {
	case state.composing && narrow:
		return "Enter send+retry  Esc cancel"
	case state.composing:
		return "Enter send guidance and retry  Esc cancel  Ctrl-U clear"
	case state.frozen:
		return "p resume display  Ctrl-C stop"
	case state.paused && state.canExtend:
		return "e Extend and continue  q leave paused  ? help"
	case state.paused && state.canRetry && narrow:
		return "r retry  g guide  q leave  ? help"
	case state.paused && state.canRetry:
		return "r retry  g guide+retry  f new session  s same session  c compact  q leave  ? help"
	case state.paused && narrow:
		return "p copy  q leave paused  ? help"
	case state.paused:
		return "? help  ↑/↓ history  j/k text  p copy  q leave paused"
	case narrow && state.driving:
		return "? help  ↑↓ history  p copy  Ctrl-C stop"
	case narrow:
		return "q detach  p copy  ? help"
	case state.driving:
		return "? help  ↑/↓ history  j/k: text  p copy  n agent  Ctrl-C stop"
	default:
		return "? help  ↑/↓ history  j/k: text  p copy  n agent  q detach"
	}
}

func watchHelpLines(state watchTTYState, width, height int) []string {
	if width < 50 {
		lines := []string{
			"HELP  ? hide · ↑/↓ activity",
			"  j/k text (either case) · n next agent",
			"  p pause to copy · a all · l logs",
		}
		if state.paused && state.canRetry {
			lines = append(lines, "r:retry g:guide f:new c:compact")
		}
		return lines
	}
	if width < 65 || height < 22 {
		lines := []string{
			"HELP  ? hides this guide",
			"  ↑/↓: activity; j/k: scroll message text",
			"  p pause to copy · n agent · a all · l logs",
		}
		if state.paused && state.canRetry && height >= 19 {
			lines = append(lines, "  r retry · g guide · f new/s same/c compact session")
		}
		return lines
	}
	lines := []string{
		"HELP  Press ? to hide this guide",
		"  ↑/↓: older/newer activity; PgUp/PgDn: jump five",
		"  j/k (either case): scroll message text; n: next agent; a: show all agents",
		"  p: pause redraw to copy; l: show/hide logs; t: tool; d: details",
	}
	if state.paused && state.canRetry {
		lines = append(lines, "  r: retry (see NEXT) · g: type guidance for the next agent, then retry")
		lines = append(lines, "  Retry in a specific agent session: f new · s same saved · c compacted")
	}
	return lines
}

func (a *App) watchHeader(runs []ledger.Run, state watchTTYState, width int) []string {
	root := runs[0]
	focused := state.focusInvocation != ""
	var lines []string
	stage, outcome := "unknown", ""
	if root.Adaptive != nil {
		stage, outcome = root.Adaptive.Stage, root.Adaptive.Outcome
	}
	status := stage
	if outcome != "" {
		status += " · " + outcome
	}
	shownID := root.RunID
	if width < 75 && len(shownID) > 12 {
		shownID = "…" + shownID[len(shownID)-8:]
	}
	if focused {
		lines = append(lines, "AGENT VIEW  "+shownID+"  ·  "+status)
	} else {
		lines = append(lines, "SDLC  "+shownID+"  ·  "+status)
		lines = append(lines, ttyWrapLabel("Task  ", a.sdlcRedactedDisplay(root.Task), width, 2)...)
	}
	if !focused && root.Adaptive != nil {
		budget := "Budget unavailable"
		if b, err := a.budgetView(root, a.policyOrDefault()); err == nil {
			budget = fmt.Sprintf("Budget  %d/%d assignments · %d/%d revisions · %s active left", b.Usage.Assignments, b.Limits.Assignments, b.Usage.Revisions, b.Limits.Revisions, time.Duration((b.Limits.Seconds-b.Usage.Seconds)*float64(time.Second)).Round(time.Second))
		}
		lines = append(lines, budget)

	}
	if !focused && len(runs) > 1 {
		var child []string
		for _, run := range runs[1:] {
			if run.Adaptive != nil {
				child = append(child, run.RunID+" "+run.Adaptive.Stage)
			}
		}
		lines = append(lines, "Children  "+strings.Join(child, " · "))
	}
	return lines
}

func (a *App) watchBottom(root ledger.Run, decisions []ledger.Decision, state watchTTYState, width, height int) ([]string, int) {
	focused := state.focusInvocation != ""
	outcome := ""
	if root.Adaptive != nil {
		outcome = root.Adaptive.Outcome
	}
	var bottom []string
	if !focused && len(decisions) > 0 {
		bottom = append(bottom, "DECISIONS  recorded routing evidence")
		count := 2
		if height < 22 {
			count = 1
		}
		for _, decision := range decisions[max(0, len(decisions)-count):] {
			line := "  " + decision.Kind + "  " + decision.Choice
			if decision.Outcome != "" {
				line += " · " + decision.Outcome
			}
			if state.details && decision.Detail != "" {
				line += " — " + decision.Detail
			}
			bottom = append(bottom, "  "+a.sdlcRedactedDisplay(strings.TrimSpace(line)))
		}
	}
	decisionRows := len(bottom)
	usage := fmt.Sprintf("Usage  %s in · %s out", app.UsageCount(state.inputTokens, state.unknownInput), app.UsageCount(state.outputTokens, state.unknownOutput))
	if state.cost != nil {
		usage += fmt.Sprintf(" · $%.4f supplied", *state.cost)
	}
	if !focused {
		bottom = append(bottom, usage)
	}
	if state.paused {
		bottom = append(bottom, "PAUSED  "+a.sdlcRedactedDisplay(state.cause))
		if outcome == adaptive.OutcomeVerificationEnvironment {
			bottom = append(bottom, "FIX  Correct the supervisor toolchain/PATH named above; verify the tool version in this terminal")
			bottom = append(bottom, "NEXT  r: re-run verification (no revision spent) · CLI: jevkit sdlc resume "+root.RunID+" --retry-failed")
		} else {
			switch {
			case state.composing:
				bottom = append(bottom, "GUIDANCE  "+watchDraftTail(state.draft, width-12)+"▏")
			case state.canRetry && state.retryAction != "":
				bottom = append(bottom, "NEXT  r: "+state.retryAction+" · g: tell the agent how to proceed first")
			case !state.canRetry:
				bottom = append(bottom, "NEXT  this pause needs a new run or a policy change; q leaves it paused")
			}
		}
	}
	recovery := a.budgetRecoveryRun(root)
	if root.Adaptive != nil && (adaptive.BudgetPause(root.Adaptive.Outcome) || recovery.RunID != root.RunID) {
		if b, err := a.budgetView(recovery, a.policyOrDefault()); err == nil {
			bottom = append(bottom, "NEXT  "+a.budgetCommand(recovery, b))
		}
		if state.canExtend {
			bottom = append(bottom, "e: Extend and continue · q: leave paused")
		}
	}
	if state.frozen {
		bottom = append(bottom, "DISPLAY FROZEN  Press p to resume updates · Ctrl-C to stop")
	}
	if state.help && height >= 16 {
		bottom = append(bottom, watchHelpLines(state, width, height)...)
	}
	bottom = append(bottom, watchControls(state, width))
	return bottom, decisionRows
}

func (a *App) watchAgentPane(runs []ledger.Run, state watchTTYState, width, available int) []string {
	focused := state.focusInvocation != ""
	var lines []string
	agents := a.discoverWatchAgents(runs)
	if len(agents) == 0 {
		message := "Waiting for the next agent invocation"
		if focused {
			message = "Starting agent invocation; waiting for runtime activity"
		}
		lines = append(lines, ttyBox("AGENT", []string{message}, width)...)
	} else {
		indices := []int{len(agents) - 1}
		if focused && state.selected < 0 {
			indices = indices[:0]
			for i := range agents {
				if agents[i].meta.Invocation == state.focusInvocation {
					indices = append(indices, i)
					break
				}
			}
			if len(indices) == 0 {
				lines = append(lines, ttyBox("AGENT", []string{"Starting agent invocation; waiting for runtime activity"}, width)...)
			}
		} else if state.selected >= 0 {
			indices[0] = state.selected % len(agents)
		}
		if state.all {
			indices = indices[:0]
			for i := range slices.Backward(agents) {
				indices = append(indices, i)
			}
		}
		for _, i := range indices {
			if available < 3 {
				break
			}
			agent := a.loadWatchAgent(agents[i])
			title := fmt.Sprintf("AGENT %d/%d  %s · %s", i+1, len(agents), agent.meta.Agent, agent.meta.Runtime)
			if agent.role != "" {
				title += " · " + agent.role
			}
			if agent.active {
				if started, err := time.Parse(time.RFC3339, agent.meta.StartedAt); err == nil {
					title += " · working " + time.Since(started).Round(time.Second).String()
				} else {
					title += " · working"
				}
			}
			body := []string{"Now  " + agent.current}
			if !state.logs && len(agent.output) > 0 {
				body = append(body, "Result  "+agent.output[len(agent.output)-1])
			}
			body = body[:min(len(body), max(1, available-2))]
			if state.logs {
				detailTitle, detail := agent.detailTitle, agent.detail
				if len(agent.history) > 0 && available-len(body) > 4 {
					index := max(0, len(agent.history)-1-min(state.scroll, len(agent.history)-1))
					rows := min(8, max(1, available-len(body)-3))
					hasDetail := len(agent.history[index].detail) > 0 || (state.scroll == 0 && len(detail) > 0) || (state.toolView && len(agent.toolDetail) > 0)
					if hasDetail {
						rows = min(rows, max(1, (available-len(body)-4)/2))
					}
					if state.all {
						rows = 1
					}
					start := max(0, index-rows+1)
					end := min(len(agent.history), start+rows)
					body = append(body, fmt.Sprintf("History  %d/%d · ↑ older / ↓ newer", index+1, len(agent.history)))
					for h := start; h < end; h++ {
						marker := "  "
						if h == index {
							marker = "› "
						}
						body = append(body, marker+agent.history[h].label)
					}
					if state.scroll > 0 || len(agent.history[index].detail) > 0 {
						detailTitle, detail = agent.history[index].detailTitle, agent.history[index].detail
					}
				}
				if state.toolView && len(agent.toolDetail) > 0 {
					detailTitle, detail = agent.toolTitle, agent.toolDetail
				}
				if len(detail) > 0 && available-len(body)-3 > 0 {
					wrapped := watchDetailRows(detailTitle, detail, max(1, width-8), a.ColorEnabled(a.Stdout))
					rows := min(len(wrapped), available-len(body)-3)
					if state.all {
						rows = min(rows, 2)
					}
					start := max(0, len(wrapped)-rows-max(0, state.detailScroll))
					end := min(len(wrapped), start+rows)
					body = append(body, fmt.Sprintf("%s  %d-%d/%d · j/J older / k/K newer", detailTitle, start+1, end, len(wrapped)))
					for _, row := range wrapped[start:end] {
						if after, ok := strings.CutPrefix(row.plain, ttyPrestyled); ok {
							body = append(body, ttyPrestyled+"  "+after)
						} else {
							body = append(body, "  "+row.plain)
						}
					}
				} else if len(agent.history) > 0 && state.scroll > 0 && !state.toolView && available-len(body) > 2 {
					body = append(body, "  No saved text for this activity")
				} else if len(agent.output) == 0 && available-len(body) > 2 {
					body = append(body, "  No text output yet; activity above updates as tools run")
				} else if len(agent.output) > 0 && available-len(body) > 2 {
					body = append(body, "Result  "+agent.output[len(agent.output)-1])
				}
			}
			box := ttyBox(title, body, width)
			lines = append(lines, box...)
			available -= len(box)
		}
	}
	return lines
}
