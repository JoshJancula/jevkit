package worker

import (
	"bytes"
	"encoding/json"
)

// StreamEvent is the common activity envelope emitted by the supported CLIs.
// Result stays raw because some runtimes emit a string and others an object.
type StreamEvent struct {
	TotalCostUSD      *float64                   `json:"total_cost_usd"`
	Usage             *StreamUsage               `json:"usage"`
	ConversationID    string                     `json:"conversation_id"`
	Type              string                     `json:"type"`
	Event             string                     `json:"event"`
	Subtype           string                     `json:"subtype"`
	CallID            string                     `json:"call_id"`
	SessionID         string                     `json:"session_id"`
	OpenCodeSessionID string                     `json:"sessionID"`
	ThreadID          string                     `json:"thread_id"`
	Result            json.RawMessage            `json:"result"`
	ToolCall          map[string]json.RawMessage `json:"tool_call"`
	Message           struct {
		Content []StreamBlock `json:"content"`
	} `json:"message"`
	Item struct {
		ID               string `json:"id"`
		Type             string `json:"type"`
		Name             string `json:"name"`
		Command          string `json:"command"`
		Text             string `json:"text"`
		Status           string `json:"status"`
		AggregatedOutput string `json:"aggregated_output"`
		Output           string `json:"output"`
		ExitCode         *int   `json:"exit_code"`
		Changes          []struct {
			Path string `json:"path"`
			Kind string `json:"kind"`
		} `json:"changes"`
	} `json:"item"`
	Part struct {
		Cost   *float64      `json:"cost"`
		Tokens *StreamTokens `json:"tokens"`
		Type   string        `json:"type"`
		Text   string        `json:"text"`
		Tool   string        `json:"tool"`
		State  struct {
			Input json.RawMessage `json:"input"`
		} `json:"state"`
	} `json:"part"`
}

type StreamBlock struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Text      string          `json:"text"`
	ToolUseID string          `json:"tool_use_id"`
	Input     json.RawMessage `json:"input"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

func (e StreamEvent) ResultText() string {
	var text string
	_ = json.Unmarshal(e.Result, &text)
	return text
}

// DecodeStreamEvent reports invalid or plain-text lines without discarding them.
func DecodeStreamEvent(raw []byte) (StreamEvent, error) {
	var event StreamEvent
	err := json.Unmarshal(raw, &event)
	return event, err
}

type StreamUsage struct {
	Input           *int64 `json:"input_tokens"`
	Output          *int64 `json:"output_tokens"`
	InputCamel      *int64 `json:"inputTokens"`
	OutputCamel     *int64 `json:"outputTokens"`
	CachedInput     *int64 `json:"cached_input_tokens"`
	CacheRead       *int64 `json:"cache_read_input_tokens"`
	CacheCreation   *int64 `json:"cache_creation_input_tokens"`
	CacheReadCamel  *int64 `json:"cacheReadTokens"`
	CacheWriteCamel *int64 `json:"cacheWriteTokens"`
}
type StreamTokens struct {
	Input  int64 `json:"input"`
	Output int64 `json:"output"`
	Cache  *struct {
		Read  *int64 `json:"read"`
		Write *int64 `json:"write"`
	} `json:"cache"`
}
type streamResult struct {
	ConversationID string       `json:"conversation_id"`
	Status         string       `json:"status"`
	Response       string       `json:"response"`
	Usage          *StreamUsage `json:"usage"`
}

func (e StreamEvent) inputTokens() int64 {
	if e.Usage == nil {
		return 0
	}
	return derefOrZero(e.Usage.Input)
}
func (e StreamEvent) outputTokens() int64 {
	if e.Usage == nil {
		return 0
	}
	return derefOrZero(e.Usage.Output)
}
func decodeStreamEvents(raw []byte) []StreamEvent {
	var events []StreamEvent
	for line := range bytes.SplitSeq(raw, []byte{'\n'}) {
		if event, err := DecodeStreamEvent(line); err == nil {
			events = append(events, event)
		}
	}
	return events
}
