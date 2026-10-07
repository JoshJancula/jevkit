package compact

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/JoshJancula/jevkit/internal/redact"
	redactconfig "github.com/JoshJancula/jevkit/internal/redact/config"

	"github.com/JoshJancula/jevkit/internal/jev"
)

// JevOptions controls optional model-assisted compaction. The zero value is
// safe: compaction is disabled by default.
type JevOptions struct {
	Enabled            bool
	Shadow             bool
	ThresholdBytes     int
	MaxLinesPerRequest int
	StateDir           string
	AuthoritativeExit  bool
	// RawPointer must contain the complete, byte-identical original output.
	RawPointer string
	Runtime    string
	// Redactor scrubs output before it reaches Jev; nil uses the built-in
	// rules. Callers pass the user's redaction config here.
	Redactor *redact.Redactor
	// NeverSend keeps output of matching commands away from Jev entirely.
	NeverSend    *redactconfig.NeverSend
	PolicyRuleID string
	Policy       *Policy
}

const (
	DefaultJevThresholdBytes  = 8192
	DefaultMaxLinesPerRequest = 255
)

func (o JevOptions) threshold() int {
	if o.ThresholdBytes <= 0 {
		return DefaultJevThresholdBytes
	}
	return o.ThresholdBytes
}

func (o JevOptions) maxLines() int {
	if o.MaxLinesPerRequest <= 0 {
		return DefaultMaxLinesPerRequest
	}
	return min(o.MaxLinesPerRequest, jev.MaxChoiceOptions)
}

type JevResult struct {
	Body string
	Used bool
	Err  error
}

// JevCompact first applies the deterministic eligibility and compaction
// guards. The model tier runs only with a verified, retrievable raw original;
// an unavailable model falls back to the deterministic result. Shadow mode
// always returns the original bytes.
func JevCompact(ctx context.Context, command, stdout, stderr string, exitStatus int, asker jev.Asker, opts JevOptions) (JevResult, Result) {
	original := joinStreams(stdout, stderr)
	passthrough := func(err error, family string) (JevResult, Result) {
		return JevResult{Body: original, Err: err}, unchanged(stdout, stderr, exitStatus, family)
	}
	if !opts.Enabled || strings.Contains(original, "[jevkit]") || strings.Contains(original, "[jevkit:") {
		return passthrough(nil, "")
	}
	base := Compact(command, stdout, stderr, exitStatus, Options{ThresholdBytes: opts.threshold(), Policy: opts.Policy})
	if !base.Compacted {
		return passthrough(nil, base.Family)
	}
	// Do not invoke the model or shorten output when the original cannot be
	// recovered. The previous v1 ranking path had no retrievable original and
	// accepted spoofed marker text as a substitute for source verification.
	if opts.RawPointer == "" {
		return passthrough(nil, base.Family)
	}
	stored, err := os.ReadFile(opts.RawPointer)
	if err != nil {
		return passthrough(fmt.Errorf("read raw original: %w", err), base.Family)
	}
	if string(stored) != original {
		return passthrough(fmt.Errorf("raw original differs from tool result"), base.Family)
	}
	if asker == nil {
		if opts.Shadow {
			return passthrough(nil, base.Family)
		}
		return JevResult{Body: joinStreams(base.Stdout, base.Stderr)}, base
	}
	return compactV2(ctx, command, stdout, stderr, exitStatus, asker, opts, base)
}
