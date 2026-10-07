package worker

import "encoding/json"

// StreamEvent is the common activity envelope emitted by the supported CLIs.
// Result stays raw because some runtimes emit a string and others an object.
type StreamEvent struct {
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
		Type  string `json:"type"`
		Text  string `json:"text"`
		Tool  string `json:"tool"`
		State struct {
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
