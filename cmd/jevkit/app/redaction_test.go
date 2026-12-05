package app_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/JoshJancula/jevkit/cmd/jevkit/app"
	"github.com/JoshJancula/jevkit/cmd/jevkit/internal/testkit"
	"github.com/JoshJancula/jevkit/internal/jev"
	"github.com/JoshJancula/jevkit/internal/redact/audit"
)

type capturingJev struct{ got []jev.Request }

func (c *capturingJev) Ask(_ context.Context, req jev.Request) (*jev.Response, error) {
	c.got = append(c.got, req)
	return &jev.Response{Answers: map[string]jev.Answer{}}, nil
}

func TestJevClientRedactsAuditsAndReviewsEverySend(t *testing.T) {
	a := testkit.NewApp(t)
	if err := os.MkdirAll(a.ConfigDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// A user literal only the user's config knows about, plus review mode.
	if err := os.WriteFile(a.UserPath(), []byte("version: 1\nliterals:\n  - corp-build-17\nreview: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	inner := &capturingJev{}
	a.NewJev = func(jev.Config, func() (string, error)) jev.Asker { return inner }
	client := app.UsageOrigin(a.JevClient(jev.Config{}, nil), "hook", "claude")
	if _, err := client.Ask(context.Background(), jev.Request{QuestionSetID: "qs", State: "deploying corp-build-17 for ops@example.com"}); err != nil {
		t.Fatal(err)
	}
	sent := inner.got[0].State
	if strings.Contains(sent, "corp-build-17") || strings.Contains(sent, "ops@example.com") {
		t.Fatalf("user config not applied before send: %q", sent)
	}
	recs, _, err := audit.Read(a.AuditPath(), time.Time{})
	if err != nil || len(recs) != 1 || recs[0].Agent != "hook:claude" || recs[0].QuestionSet != "qs" || recs[0].Hits["builtin.email"] != 1 {
		t.Fatalf("audit = %+v, %v", recs, err)
	}
	stored, err := (&audit.Review{Path: a.ReviewPath(), Enabled: true}).Last(0)
	if err != nil || len(stored) != 1 || stored[0].Payload != sent {
		t.Fatalf("review = %+v, %v", stored, err)
	}
}
