package mcp

import (
	"path/filepath"
	"time"

	"github.com/JoshJancula/jevkit/internal/jsonl"

	"github.com/JoshJancula/jevkit/internal/redact"
)

// AuditQuestion is one question's privacy-safe shape in an audit entry: its
// id, declared type and byte counts, never its instructions or criteria
// text.
type AuditQuestion struct {
	ID              string `json:"id"`
	Type            string `json:"type"`
	InstructionsLen int    `json:"instructionsBytes"`
	CriteriaLen     int    `json:"criteriaBytes"`
}

// AuditEntry is one jev_ask call: identifying and size/redaction metadata
// only. It never carries state, instructions or criteria text.
type AuditEntry struct {
	Timestamp     string          `json:"timestamp"`
	Tool          string          `json:"tool"`
	Caller        string          `json:"caller"`
	Unregistered  bool            `json:"unregistered"`
	StateBytes    int             `json:"stateBytes"`
	Questions     []AuditQuestion `json:"questions"`
	RedactionHits map[string]int  `json:"redactionHits,omitempty"`
}

// AuditPath is <stateDir>/jevkit/jev-ask-audit.jsonl.
func AuditPath(stateDir string) string {
	return filepath.Join(stateDir, "jevkit", "jev-ask-audit.jsonl")
}

// AppendAudit writes e as one line under an exclusive lock, defaulting the
// timestamp to now (UTC). A missing stateDir disables auditing entirely; the
// caller should not invoke this when stateDir is empty.
func AppendAudit(stateDir string, e AuditEntry) error {
	if e.Timestamp == "" {
		e.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	return jsonl.Append(AuditPath(stateDir), e)
}

// mergeHits tallies hits by rule id, dropping the count entirely when there
// were none so the field stays omitted rather than an empty object.
func mergeHits(groups ...[]redact.Hit) map[string]int {
	out := map[string]int{}
	for _, hits := range groups {
		for _, h := range hits {
			out[h.RuleID] += h.Count
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
