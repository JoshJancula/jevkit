package sdlc

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/JoshJancula/jevkit/internal/redact"
	"github.com/JoshJancula/jevkit/internal/sdlc/ledger"
	"github.com/JoshJancula/jevkit/internal/sdlc/worker"
)

func watchTail(path string, maxBytes int64) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil
	}
	start := max(int64(0), info.Size()-maxBytes)
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return nil
	}
	raw, _ := io.ReadAll(io.LimitReader(f, maxBytes))
	if start > 0 {
		if end := strings.IndexByte(string(raw), '\n'); end >= 0 {
			return raw[end+1:]
		}
		return nil
	}
	return raw
}

func (a *App) discoverWatchAgents(runs []ledger.Run) []watchAgent {
	var agents []watchAgent
	for _, run := range runs {
		dir := filepath.Join(a.SDLCRunsDir(), run.RunID, "logs")
		metas, _ := worker.ListLogMetas(dir)
		for _, meta := range metas {
			workDir := run.WorkDir
			if workDir == "" {
				workDir = a.WorkDir
			}
			agent := watchAgent{meta: meta, dir: dir, workDir: workDir, current: "Waiting for runtime activity"}
			if run.Adaptive != nil {
				for _, pending := range run.Adaptive.Pending() {
					if pending.InvocationID == meta.Invocation {
						agent.active, agent.role = true, pending.Role
					}
				}
			}
			agents = append(agents, agent)
		}
	}
	sort.SliceStable(agents, func(i, j int) bool { return agents[i].meta.StartedAt < agents[j].meta.StartedAt })
	return agents
}

// watchAgentStamp tracks every stream used by a rendered agent view.

type watchAgentStamp struct {
	size int64
	mod  time.Time
}

type watchAgentCache struct {
	stamp    [3]watchAgentStamp
	workDir  string
	redactor *redact.Redactor
	agent    watchAgent
}

func (a *App) loadWatchAgent(agent watchAgent) watchAgent {
	_, redactor, err := a.Redaction(nil)
	if err != nil {
		return agent
	}
	key := filepath.Join(agent.dir, agent.meta.Invocation)
	var stamp [3]watchAgentStamp
	for i, suffix := range []string{".lines.jsonl", ".stdout", ".stderr"} {
		if info, err := os.Stat(key + suffix); err == nil {
			stamp[i] = watchAgentStamp{info.Size(), info.ModTime()}
		}
	}
	if a.watchCache == nil {
		a.watchCache = map[string]watchAgentCache{}
	}
	if cached, ok := a.watchCache[key]; ok && cached.stamp == stamp && cached.workDir == agent.workDir && cached.redactor == redactor && cached.agent.active == agent.active && cached.agent.role == agent.role {
		return cached.agent
	}
	redact := func(s string) string {
		clean, err := redactor.Apply(s)
		if err != nil {
			return "[activity unavailable]"
		}
		return ttyClean(clean.Text)
	}
	redactLine := func(s string) string {
		clean, err := redactor.Apply(s)
		if err != nil {
			return "[activity unavailable]"
		}
		return ttySafeLine(clean.Text)
	}
	raw := watchTail(filepath.Join(agent.dir, agent.meta.Invocation+".lines.jsonl"), 1<<20)
	var recent []string
	var history []watchHistory
	var toolTitle string
	var toolDetail []string
	activeTools := map[string]string{}
	var activeOrder []string
	for line := range strings.SplitSeq(string(raw), "\n") {
		var saved worker.LogLine
		if json.Unmarshal([]byte(line), &saved) != nil {
			continue
		}
		var decoded *worker.StreamEvent
		if event, err := worker.DecodeStreamEvent([]byte(saved.Text)); err == nil {
			decoded = &event
		}
		previewTitle, previewDetail := watchToolPreview(saved.Text, decoded)
		if len(previewDetail) == 0 {
			previewTitle, previewDetail = watchCodexToolPreview(saved.Text, decoded)
		}
		if len(previewDetail) == 0 {
			previewTitle, previewDetail = watchClaudeToolResult(saved.Text, decoded)
		}
		if len(previewDetail) == 0 {
			previewTitle, previewDetail = watchEditPreview(saved.Text, agent.workDir, decoded)
		}
		fileLabel, fileTitle, fileDetail := watchFileChanges(saved.Text, agent.workDir, decoded)
		if fileLabel != "" {
			previewTitle, previewDetail = fileTitle, fileDetail
		}
		if len(previewDetail) > 0 {
			toolTitle, toolDetail = previewTitle, previewDetail
		}
		activity, key, started, completed := watchActivity(saved, decoded)
		if fileLabel != "" {
			activity = fileLabel
		}
		if activity == "" {
			continue
		}
		activity = redact(activity)
		if started && key != "" {
			activeTools[key] = activity
			activeOrder = append(activeOrder, key)
		}
		if completed && key != "" {
			delete(activeTools, key)
		}
		recent = append(recent, activity)
		event := watchHistory{key: key, started: started, label: activity, detailTitle: redact(previewTitle)}
		for _, detail := range previewDetail {
			event.detail = append(event.detail, redactLine(detail))
		}
		updated := false
		if completed && key != "" {
			for h := len(history) - 1; h >= 0; h-- {
				if history[h].key == key && history[h].started {
					history[h] = event
					updated = true
					break
				}
			}
		}
		if !updated {
			history = append(history, event)
			if len(history) > 200 {
				history = history[1:]
			}
		}
	}
	if len(recent) > 3 {
		recent = recent[len(recent)-3:]
	}
	agent.recent = recent
	agent.history = history
	for _, a := range slices.Backward(activeOrder) {
		if current, ok := activeTools[a]; ok {
			agent.current = current
			break
		}
	}
	if agent.current == "Waiting for runtime activity" && len(recent) > 0 {
		agent.current = recent[len(recent)-1]
	}
	if !agent.active {
		agent.current = "Invocation finished"
	}
	var finalTitle string
	var finalDetail []string
	for _, stream := range []string{"stdout", "stderr"} {
		for line := range strings.SplitSeq(string(watchTail(filepath.Join(agent.dir, agent.meta.Invocation+"."+stream), 64<<10)), "\n") {
			if summary := sdlcStreamSummary(stream, line); summary != "" {
				agent.output = append(agent.output, redact(stream+": "+summary))
			}
			if stream == "stdout" {
				if title, detail := watchFinalPreview(line); len(detail) > 0 {
					finalTitle, finalDetail = title, detail
				}
			}
		}
	}
	if len(agent.output) > 2 {
		agent.output = agent.output[len(agent.output)-2:]
	}
	if !agent.active {
		for _, v := range slices.Backward(agent.output) {
			if after, ok := strings.CutPrefix(v, "stdout: result "); ok {
				outcome := after
				if before, _, ok := strings.Cut(outcome, ":"); ok {
					agent.current = "Invocation finished: " + before
				}
				break
			}
			if after, ok := strings.CutPrefix(v, "stdout: reported "); ok {
				agent.current = "Invocation finished: " + after
				break
			}
		}
	}
	agent.toolTitle, agent.toolDetail = redact(toolTitle), toolDetail
	for j := range agent.toolDetail {
		agent.toolDetail[j] = redactLine(agent.toolDetail[j])
	}
	agent.detailTitle, agent.detail = agent.toolTitle, agent.toolDetail
	if len(finalDetail) > 0 {
		agent.detailTitle, agent.detail = finalTitle, finalDetail
		for j := range agent.detail {
			agent.detail[j] = redactLine(agent.detail[j])
		}
		agent.history = append(agent.history, watchHistory{label: redact(finalTitle), detailTitle: redact(finalTitle), detail: agent.detail})
	}
	if len(a.watchCache) >= 256 {
		clear(a.watchCache)
	}
	a.watchCache[key] = watchAgentCache{stamp: stamp, workDir: agent.workDir, redactor: redactor, agent: agent}
	return agent
}

func watchActivity(saved worker.LogLine, decoded ...*worker.StreamEvent) (label, key string, started, completed bool) {
	if saved.Stream == "stderr" {
		return "stderr: " + shortProgressText(saved.Text, 120), "", false, false
	}
	event, valid := decodedWatchEvent(saved.Text, decoded)
	if !valid {
		return shortProgressText(saved.Text, 120), "", false, false
	}
	if event.Type == "" {
		event.Type = event.Event
	}
	switch event.Type {
	case "tool_call":
		name, target := watchTool(event.ToolCall)
		key = event.CallID
		if key == "" {
			key = name + " " + target
		}
		started, completed = event.Subtype == "started", event.Subtype == "completed"
		label = name
		if target != "" {
			label += " " + target
		}
		if completed {
			label += " done"
		}
		return label, key, started, completed
	case "item.started", "item.completed":
		switch event.Item.Type {
		case "command_execution":
			label = "Running " + shortProgressText(event.Item.Command, 120)
		case "file_change":
			label = "Editing files"
		case "agent_message":
			if event.Item.Text != "" {
				return "Says: " + shortProgressText(event.Item.Text, 120), event.Item.ID, false, true
			}
			label = "Agent message"
		default:
			label = strings.ReplaceAll(event.Item.Type, "_", " ")
			if event.Item.Name != "" {
				label += " " + event.Item.Name
			}
		}
		if event.Type == "item.completed" {
			label += " done"
		}
		key = event.Item.ID
		return label, key, event.Type == "item.started", event.Type == "item.completed"
	case "assistant":
		// Claude often puts explanatory text before a tool_use block in one
		// assistant event. Keep the pending tool request visible while it runs.
		for _, content := range event.Message.Content {
			if content.Type == "tool_use" {
				var input struct {
					FilePath string `json:"file_path"`
					Path     string `json:"path"`
					Command  string `json:"command"`
					Pattern  string `json:"pattern"`
					Query    string `json:"query"`
				}
				_ = json.Unmarshal(content.Input, &input)
				label = "Using " + content.Name
				if target := cmp.Or(input.FilePath, input.Path, input.Command, input.Pattern, input.Query); target != "" {
					label += " " + shortProgressText(target, 100)
				}
				return label, content.ID, content.ID != "", false
			}
		}
	case "user":
		for _, content := range event.Message.Content {
			if content.Type == "tool_result" {
				return "Tool result received", content.ToolUseID, false, content.ToolUseID != ""
			}
		}
		for _, content := range event.Message.Content {
			if content.Type == "text" && strings.TrimSpace(content.Text) != "" {
				if reply, err := worker.ParseReply([]byte(content.Text)); err == nil {
					return "Reported " + reply.Outcome, "", false, false
				}
				return "Says: " + shortProgressText(content.Text, 150), "", false, false
			}
		}
	case "tool_use":
		if event.Part.Tool != "" {
			label = "Using " + event.Part.Tool
			var input watchEditInput
			_ = json.Unmarshal(event.Part.State.Input, &input)
			if path := cmp.Or(input.FilePath2, input.FilePath); path != "" {
				label += " " + filepath.Base(path)
			}
			return label, "", false, false
		}
	case "text":
		if event.Part.Text != "" {
			if reply, err := worker.ParseReply([]byte(event.Part.Text)); err == nil {
				return "Reported " + reply.Outcome, "", false, false
			}
			return "Says: " + shortProgressText(event.Part.Text, 150), "", false, false
		}
	}
	return "", "", false, false
}

func watchCodexToolPreview(raw string, decoded ...*worker.StreamEvent) (string, []string) {
	event, valid := decodedWatchEvent(raw, decoded)
	if !valid || event.Type != "item.completed" {
		return "", nil
	}
	if event.Item.Type == "agent_message" && event.Item.Text != "" {
		return "Agent text", formatWatchExcerpt(event.Item.Text, 80)
	}
	if event.Item.Type != "command_execution" {
		return "", nil
	}
	content := event.Item.AggregatedOutput
	if content == "" {
		content = event.Item.Output
	}
	if content == "" && event.Item.ExitCode == nil {
		return "", nil
	}
	title := "Tool result · " + shortProgressText(event.Item.Command, 100)
	if event.Item.ExitCode != nil {
		title += fmt.Sprintf(" (exit %d)", *event.Item.ExitCode)
	}
	if content == "" {
		content = "Command finished with no text output"
	}
	return title, formatWatchExcerpt(content, 80)
}

func watchFileChanges(raw, workDir string, decoded ...*worker.StreamEvent) (label, title string, detail []string) {
	event, valid := decodedWatchEvent(raw, decoded)
	if !valid || event.Item.Type != "file_change" || len(event.Item.Changes) == 0 {
		return "", "", nil
	}
	if event.Type != "item.started" && event.Type != "item.completed" {
		return "", "", nil
	}
	var names, inside []string
	for _, change := range event.Item.Changes {
		if change.Path == "" {
			continue
		}
		path := filepath.Clean(change.Path)
		if filepath.IsAbs(path) {
			if relative, err := filepath.Rel(workDir, path); err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				path = relative
				inside = append(inside, path)
			} else {
				path = filepath.Base(path) + " (outside project)"
			}
		} else if path != ".." && !strings.HasPrefix(path, ".."+string(filepath.Separator)) {
			inside = append(inside, path)
		}
		path = filepath.ToSlash(path)
		names = append(names, path)
		if len(detail) < 20 {
			kind := change.Kind
			if kind == "" {
				kind = "changed"
			}
			detail = append(detail, kind+"  "+path)
		}
	}
	if len(names) == 0 {
		return "", "", nil
	}
	if len(names) > len(detail) {
		detail = append(detail, fmt.Sprintf("… %d more files", len(names)-len(detail)))
	}
	label = "Editing " + strings.Join(names[:min(2, len(names))], ", ")
	if len(names) > 2 {
		label += fmt.Sprintf(" +%d more", len(names)-2)
	}
	if event.Type == "item.completed" {
		if event.Item.Status == "failed" || event.Item.Status == "cancelled" {
			return label + " failed", "File change failed", detail
		}
		label += " done"
		// Codex reports paths only; show what the files now differ by.
		return label, "Files changed", append(detail, watchWorkDiff(workDir, inside)...)
	}
	return label, "Files being edited", detail
}

// watchEditInput is the edit payload shared by Claude (snake_case) and
// opencode (camelCase) file tools.

type watchEditInput struct {
	FilePath  string `json:"file_path"`
	FilePath2 string `json:"filePath"`
	OldString string `json:"old_string"`
	OldStr2   string `json:"oldString"`
	NewString string `json:"new_string"`
	NewStr2   string `json:"newString"`
	Content   string `json:"content"`
	Edits     []struct {
		OldString string `json:"old_string"`
		NewString string `json:"new_string"`
	} `json:"edits"`
}

// watchEditPreview turns an Edit/Write/MultiEdit tool call into diff rows.

func watchEditPreview(raw, workDir string, decoded ...*worker.StreamEvent) (string, []string) {
	event, valid := decodedWatchEvent(raw, decoded)
	if !valid {
		return "", nil
	}
	var name string
	var input json.RawMessage
	switch event.Type {
	case "assistant":
		for _, block := range event.Message.Content {
			if block.Type == "tool_use" {
				name, input = block.Name, block.Input
			}
		}
	case "tool_use":
		name, input = event.Part.Tool, event.Part.State.Input
	}
	var in watchEditInput
	if len(input) == 0 || json.Unmarshal(input, &in) != nil {
		return "", nil
	}
	path := cmp.Or(in.FilePath, in.FilePath2)
	if path == "" {
		return "", nil
	}
	if relative, err := filepath.Rel(workDir, path); err == nil && filepath.IsAbs(path) && !strings.HasPrefix(relative, "..") {
		path = relative
	} else if filepath.IsAbs(path) {
		path = filepath.Base(path) + " (outside project)"
	}
	path = filepath.ToSlash(path)
	switch strings.ToLower(name) {
	case "edit":
		return "Edit · " + path, editDiffLines(path, cmp.Or(in.OldString, in.OldStr2), cmp.Or(in.NewString, in.NewStr2))
	case "multiedit":
		var lines []string
		for i, edit := range in.Edits {
			diff := editDiffLines(path, edit.OldString, edit.NewString)
			if i > 0 {
				diff = diff[2:] // one ---/+++ header per file
			}
			lines = append(lines, diff...)
		}
		return "Edit · " + path, lines
	case "write":
		return "Write · " + path, editDiffLines(path, "", in.Content)
	}
	return "", nil
}

func watchTool(calls map[string]json.RawMessage) (name, target string) {
	for _, candidate := range []string{"readToolCall", "grepToolCall", "globToolCall", "shellToolCall", "mcpToolCall", "getMcpToolsToolCall", "editToolCall", "writeToolCall", "webFetchToolCall"} {
		raw, ok := calls[candidate]
		if !ok {
			continue
		}
		var call struct {
			Args struct {
				Path     string `json:"path"`
				Pattern  string `json:"pattern"`
				Command  string `json:"command"`
				ToolName string `json:"toolName"`
				URL      string `json:"url"`
			} `json:"args"`
		}
		_ = json.Unmarshal(raw, &call)
		name = strings.TrimSuffix(candidate, "ToolCall")
		switch name {
		case "read":
			name, target = "Reading", call.Args.Path
		case "grep":
			name, target = "Searching", call.Args.Pattern
		case "glob":
			name, target = "Finding files", call.Args.Pattern
		case "shell":
			name, target = "Running", call.Args.Command
		case "mcp", "getMcpTools":
			name, target = "Using tool", call.Args.ToolName
		case "edit":
			name, target = "Editing", call.Args.Path
		case "write":
			name, target = "Writing", call.Args.Path
		case "webFetch":
			name, target = "Fetching", call.Args.URL
		}
		return name, shortProgressText(target, 120)
	}
	return "Using tool", ""
}

func watchFinalPreview(raw string, decoded ...*worker.StreamEvent) (string, []string) {
	event, valid := decodedWatchEvent(raw, decoded)
	if !valid {
		return "", nil
	}
	text := event.ResultText()
	if text == "" && event.Type == "assistant" {
		for _, part := range event.Message.Content {
			if part.Type == "text" {
				text = part.Text
			}
		}
	}
	if text == "" {
		text = event.Part.Text
	}
	if text == "" {
		return "", nil
	}
	if reply, err := worker.ParseReply([]byte(text)); err == nil {
		return "Agent result · " + reply.Outcome, formatWatchExcerpt(reply.Content, 80)
	}
	if event.Type == "assistant" || event.Part.Text != "" {
		return "Agent text", formatWatchExcerpt(text, 40)
	}
	return "", nil
}

func watchToolPreview(raw string, decoded ...*worker.StreamEvent) (string, []string) {
	event, valid := decodedWatchEvent(raw, decoded)
	if !valid || event.Type != "tool_call" || event.Subtype != "completed" {
		return "", nil
	}
	name, target := watchTool(event.ToolCall)
	if _, schema := event.ToolCall["getMcpToolsToolCall"]; schema {
		return "", nil
	}
	var payload json.RawMessage
	for _, key := range []string{"readToolCall", "grepToolCall", "globToolCall", "shellToolCall", "mcpToolCall", "editToolCall", "writeToolCall", "webFetchToolCall"} {
		if raw, ok := event.ToolCall[key]; ok {
			payload = raw
			break
		}
	}
	if len(payload) == 0 {
		return "", nil
	}
	var call struct {
		Result struct {
			Success json.RawMessage `json:"success"`
			Error   json.RawMessage `json:"error"`
		} `json:"result"`
	}
	if json.Unmarshal(payload, &call) != nil {
		return "", nil
	}
	title := "Tool result · " + name
	if target != "" {
		title += " " + target
	}
	if len(call.Result.Error) > 0 {
		var message string
		if json.Unmarshal(call.Result.Error, &message) != nil {
			message = string(call.Result.Error)
		}
		return title, formatWatchExcerpt("Error: "+message, 12)
	}
	var success struct {
		Content          json.RawMessage `json:"content"`
		Stdout           string          `json:"stdout"`
		Output           string          `json:"output"`
		WorkspaceResults map[string]struct {
			Content struct {
				Matches []struct {
					File    string `json:"file"`
					Matches []struct {
						LineNumber int    `json:"lineNumber"`
						Content    string `json:"content"`
					} `json:"matches"`
				} `json:"matches"`
			} `json:"content"`
		} `json:"workspaceResults"`
	}
	if json.Unmarshal(call.Result.Success, &success) != nil {
		return "", nil
	}
	var content string
	_ = json.Unmarshal(success.Content, &content)
	if content == "" {
		content = success.Stdout
	}
	if content == "" {
		content = success.Output
	}
	if content != "" {
		return title, formatWatchExcerpt(content, 80)
	}
	var paths []string
	for path := range success.WorkspaceResults {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	var matches []string
	for _, path := range paths {
		for _, group := range success.WorkspaceResults[path].Content.Matches {
			for _, match := range group.Matches {
				matches = append(matches, fmt.Sprintf("%s:%d  %s", group.File, match.LineNumber, match.Content))
				if len(matches) >= 80 {
					return title, matches
				}
			}
		}
	}
	return title, matches
}

func watchClaudeToolResult(raw string, decoded ...*worker.StreamEvent) (string, []string) {
	event, valid := decodedWatchEvent(raw, decoded)
	if !valid || event.Type != "user" {
		return "", nil
	}
	for _, block := range event.Message.Content {
		if block.Type != "tool_result" {
			continue
		}
		title := "Tool result"
		if block.IsError {
			title = "Tool error"
		}
		var content string
		if json.Unmarshal(block.Content, &content) != nil {
			var parts []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			}
			if json.Unmarshal(block.Content, &parts) == nil {
				for _, part := range parts {
					if part.Type == "text" && part.Text != "" {
						content += part.Text + "\n"
					}
				}
			}
		}
		if strings.TrimSpace(content) == "" {
			content = "Tool completed with no text output"
		}
		return title, formatWatchExcerpt(content, 80)
	}
	return "", nil
}

func formatWatchExcerpt(content string, maxLines int) []string {
	if len(content) > 32<<10 {
		content = content[:32<<10]
	}
	var lines []string
	inCode := false
	for raw := range strings.SplitSeq(content, "\n") {
		line := strings.TrimRight(raw, "\r\t ")
		if strings.TrimSpace(line) == "" && !inCode {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inCode = !inCode
			line = "┃ " + strings.TrimSpace(line)
		} else if inCode || strings.HasPrefix(line, "    ") {
			line = "┃ " + line
		}
		lines = append(lines, ttySafeLine(line))
		if len(lines) >= maxLines {
			lines = append(lines, "… more in sdlc logs")
			break
		}
	}
	return lines
}

// watchDraftTail keeps the end of a long guidance draft visible while typing.

func decodedWatchEvent(raw string, decoded []*worker.StreamEvent) (worker.StreamEvent, bool) {
	if len(decoded) > 0 {
		if decoded[0] == nil {
			return worker.StreamEvent{}, false
		}
		return *decoded[0], true
	}
	event, err := worker.DecodeStreamEvent([]byte(raw))
	return event, err == nil
}
