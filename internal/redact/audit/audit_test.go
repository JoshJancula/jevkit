package audit_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/JoshJancula/jevkit/internal/jev"
	"github.com/JoshJancula/jevkit/internal/redact"
	"github.com/JoshJancula/jevkit/internal/redact/audit"
	"github.com/JoshJancula/jevkit/internal/redact/config"
)

const (
	secret = "hunter2-SEEDED-secret-9271"
	email  = "seeded.person@example.com"
)

func loadCfg(t *testing.T, environ ...string) *config.Config {
	t.Helper()
	cfg, err := config.Load(config.LoadOptions{Environ: environ})
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

type fakeJev struct{ sent []jev.Request }

func (f *fakeJev) Ask(_ context.Context, req jev.Request) (*jev.Response, error) {
	f.sent = append(f.sent, req)
	return &jev.Response{}, nil
}

// newGate builds a gate over a recording client, writing under dir.
func newGate(t *testing.T, dir string, review bool) (*audit.Gate, *fakeJev) {
	t.Helper()
	inner := &fakeJev{}
	return &audit.Gate{
		Inner: inner,
		Load: func() (*config.Config, *redact.Redactor, error) {
			cfg := loadCfg(t)
			cfg.Review = review
			r, err := cfg.Redactor()
			return cfg, r, err
		},
		Log:        &audit.Log{Path: filepath.Join(dir, "state", audit.FileName)},
		ReviewPath: filepath.Join(dir, "state", audit.ReviewFileName),
		Agent:      func(context.Context) string { return "claude" },
	}, inner
}

func perm(t *testing.T, path string) os.FileMode {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Mode().Perm()
}

func TestGateRedactsAndAuditsRuleIDsAndCountsButNoContent(t *testing.T) {
	g, inner := newGate(t, t.TempDir(), false)
	text := "password=" + secret + "\ncontact " + email + " and " + email + "\n"
	if _, err := g.Ask(context.Background(), jev.Request{QuestionSetID: "classify", State: text}); err != nil {
		t.Fatal(err)
	}
	if len(inner.sent) != 1 || strings.Contains(inner.sent[0].State, secret) || strings.Contains(inner.sent[0].State, email) {
		t.Fatalf("sent state not redacted: %+v", inner.sent)
	}
	raw, err := os.ReadFile(g.Log.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{secret, email, "seeded.person", "hunter2"} {
		if bytes.Contains(raw, []byte(leak)) {
			t.Errorf("audit log contains %q: %s", leak, raw)
		}
	}
	for _, want := range []string{`"agent":"claude"`, `"question_set":"classify"`, `"builtin.email":2`, `"builtin.credential-assignment"`, `"bytes_before":`, `"bytes_after":`} {
		if !bytes.Contains(raw, []byte(want)) {
			t.Errorf("audit line missing %s: %s", want, raw)
		}
	}
	recs, _, err := audit.Read(g.Log.Path, time.Time{})
	if err != nil || len(recs) != 1 {
		t.Fatalf("recs=%v err=%v", recs, err)
	}
	if recs[0].BytesBefore != len(text) || recs[0].BytesAfter != len(inner.sent[0].State) {
		t.Errorf("bytes %d/%d, want %d/%d", recs[0].BytesBefore, recs[0].BytesAfter, len(text), len(inner.sent[0].State))
	}
	if runtime.GOOS != "windows" && perm(t, g.Log.Path) != 0o600 {
		t.Errorf("audit log mode %v", perm(t, g.Log.Path))
	}
}

func TestGateAuditsWhatCallersRedactedFirst(t *testing.T) {
	g, inner := newGate(t, t.TempDir(), false)
	r, err := loadCfg(t).Redactor()
	if err != nil {
		t.Fatal(err)
	}
	ctx := audit.Track(context.Background())
	original := "mail " + email + " and " + email
	res, err := r.Apply(original)
	if err != nil {
		t.Fatal(err)
	}
	audit.Note(ctx, original, res.Text, res.Hits)
	for range 2 {
		if _, err := g.Ask(ctx, jev.Request{State: res.Text}); err != nil {
			t.Fatal(err)
		}
	}
	if inner.sent[0].State != res.Text {
		t.Fatalf("already-redacted state changed: %q", inner.sent[0].State)
	}
	recs, _, _ := audit.Read(g.Log.Path, time.Time{})
	if len(recs) != 2 || recs[0].Hits["builtin.email"] != 2 || recs[0].BytesBefore != len(original) {
		t.Fatalf("first send = %+v", recs)
	}
	if len(recs[1].Hits) != 0 || recs[1].BytesBefore != len(res.Text) {
		t.Fatalf("second send re-credited the same redactions: %+v", recs[1])
	}
}

func TestGateKeepsCleanJSONStateBytesAndRedactsDirtyJSON(t *testing.T) {
	g, inner := newGate(t, t.TempDir(), false)
	clean := `{"b": 1,  "a": "fine"}`
	dirty := `{"note":"mail ` + email + `"}`
	for _, s := range []string{clean, dirty} {
		if _, err := g.Ask(context.Background(), jev.Request{State: s}); err != nil {
			t.Fatal(err)
		}
	}
	if inner.sent[0].State != clean {
		t.Errorf("clean JSON rewritten: %q", inner.sent[0].State)
	}
	if strings.Contains(inner.sent[1].State, email) || !strings.HasPrefix(inner.sent[1].State, `{"note":`) {
		t.Errorf("dirty JSON = %q", inner.sent[1].State)
	}
}

func TestGateFailsClosed(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	g, inner := newGate(t, dir, false)
	g.Log.Path = filepath.Join(blocker, audit.FileName)
	if _, err := g.Ask(context.Background(), jev.Request{State: "hi"}); err == nil || len(inner.sent) != 0 {
		t.Fatalf("unauditable send went out: err=%v sent=%v", err, inner.sent)
	}
	g, inner = newGate(t, dir, false)
	g.Load = func() (*config.Config, *redact.Redactor, error) { return nil, nil, errors.New("bad config") }
	if _, err := g.Ask(context.Background(), jev.Request{State: "hi"}); err == nil || len(inner.sent) != 0 {
		t.Fatalf("send went out with a broken config: err=%v sent=%v", err, inner.sent)
	}
}

func TestAuditLabelsCannotCarryText(t *testing.T) {
	l := &audit.Log{Path: filepath.Join(t.TempDir(), audit.FileName)}
	if err := l.Append(audit.Record{Time: time.Now(), Agent: "a b\n" + secret + strings.Repeat("x", 200), QuestionSet: "q\"}"}); err != nil {
		t.Fatal(err)
	}
	recs, skipped, err := audit.Read(l.Path, time.Time{})
	if err != nil || skipped != 0 || len(recs) != 1 {
		t.Fatalf("recs=%v skipped=%d err=%v", recs, skipped, err)
	}
	if len(recs[0].Agent) > 64 || strings.ContainsAny(recs[0].Agent+recs[0].QuestionSet, " \n\"{}") {
		t.Errorf("labels not cleaned: %q %q", recs[0].Agent, recs[0].QuestionSet)
	}
}

func TestSummaryAggregationAndSince(t *testing.T) {
	path := filepath.Join(t.TempDir(), audit.FileName)
	l := &audit.Log{Path: path}
	base := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	for i, r := range []audit.Record{
		{Time: base, Agent: "claude", QuestionSet: "a", BytesBefore: 100, BytesAfter: 80, Hits: map[string]int{"builtin.email": 2}},
		{Time: base.Add(24 * time.Hour), Agent: "codex", QuestionSet: "a", BytesBefore: 50, BytesAfter: 50, Hits: map[string]int{"builtin.email": 1, "builtin.home-path": 4}},
		{Time: base.Add(48 * time.Hour), Agent: "claude", QuestionSet: "b", BytesBefore: 10, BytesAfter: 9},
	} {
		if err := l.Append(r); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
	}
	if f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0); f != nil {
		_, _ = f.WriteString("not json\n")
		_ = f.Close()
	}
	recs, skipped, err := audit.Read(path, time.Time{})
	if err != nil || skipped != 1 || len(recs) != 3 {
		t.Fatalf("recs=%d skipped=%d err=%v", len(recs), skipped, err)
	}
	s := audit.Summarize(recs)
	if s.Sends != 3 || s.BytesBefore != 160 || s.BytesAfter != 139 {
		t.Errorf("totals %+v", s)
	}
	if s.Agents["claude"] != 2 || s.Agents["codex"] != 1 || s.QuestionSets["a"] != 2 {
		t.Errorf("groups %+v", s)
	}
	if s.Hits["builtin.email"] != 3 || s.Hits["builtin.home-path"] != 4 {
		t.Errorf("hits %+v", s.Hits)
	}
	if !s.First.Equal(base) || !s.Last.Equal(base.Add(48*time.Hour)) {
		t.Errorf("range %v..%v", s.First, s.Last)
	}
	if got := audit.SortedKeys(s.Hits); got[0] != "builtin.home-path" {
		t.Errorf("order %v", got)
	}
	late, _, _ := audit.Read(path, base.Add(12*time.Hour))
	if len(late) != 2 {
		t.Errorf("since kept %d, want 2", len(late))
	}
	if r, _, err := audit.Read(filepath.Join(t.TempDir(), "none"), time.Time{}); err != nil || r != nil {
		t.Errorf("missing file: %v %v", r, err)
	}
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func TestReviewHonorsMaxTTLAndPerms(t *testing.T) {
	c := &clock{time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)}
	rv := &audit.Review{Path: filepath.Join(t.TempDir(), "state", audit.ReviewFileName), Enabled: true, Max: 3, TTL: time.Hour, Now: c.now}
	for i := 0; i < 5; i++ {
		if err := rv.Add(audit.Entry{Agent: "a", QuestionSet: "q", Payload: "p" + string(rune('0'+i))}); err != nil {
			t.Fatal(err)
		}
		c.t = c.t.Add(10 * time.Minute)
	}
	got, err := rv.Last(0)
	if err != nil || len(got) != 3 || got[0].Payload != "p2" || got[2].Payload != "p4" {
		t.Fatalf("max not honored: %+v err=%v", got, err)
	}
	if got, _ = rv.Last(2); len(got) != 2 || got[1].Payload != "p4" {
		t.Errorf("last 2: %+v", got)
	}
	if runtime.GOOS != "windows" {
		if perm(t, rv.Path) != 0o600 {
			t.Errorf("store mode %v", perm(t, rv.Path))
		}
		if perm(t, filepath.Dir(rv.Path)) != 0o700 {
			t.Errorf("dir mode %v", perm(t, filepath.Dir(rv.Path)))
		}
	}
	// p2 was stored 20+ min before p4; advance so p2 and p3 expire but p4 lives.
	c.t = c.t.Add(30 * time.Minute) // now = start+80m; p2@20m (60m old: expired), p3@30m, p4@40m
	got, err = rv.Last(0)
	if err != nil || len(got) != 2 || got[0].Payload != "p3" {
		t.Fatalf("ttl purge: %+v err=%v", got, err)
	}
	if data, _ := os.ReadFile(rv.Path); strings.Contains(string(data), "p2") {
		t.Errorf("expired payload still on disk: %s", data)
	}
	c.t = c.t.Add(24 * time.Hour)
	if got, _ = rv.Last(0); len(got) != 0 {
		t.Errorf("everything should have expired: %+v", got)
	}
	if _, err := os.Stat(rv.Path); !os.IsNotExist(err) {
		t.Errorf("empty store should be removed: %v", err)
	}
	// An Add purges expired entries too.
	_ = rv.Add(audit.Entry{Payload: "old"})
	c.t = c.t.Add(2 * time.Hour)
	_ = rv.Add(audit.Entry{Payload: "new"})
	if data, _ := os.ReadFile(rv.Path); strings.Contains(string(data), "old") || !strings.Contains(string(data), "new") {
		t.Errorf("add did not purge: %s", data)
	}
}

func TestReviewDisabledStoresNothingAndPurges(t *testing.T) {
	path := filepath.Join(t.TempDir(), audit.ReviewFileName)
	on := &audit.Review{Path: path, Enabled: true}
	if err := on.Add(audit.Entry{Payload: "sensitive"}); err != nil {
		t.Fatal(err)
	}
	off := &audit.Review{Path: path}
	if got, err := off.Last(5); err != nil || len(got) != 0 {
		t.Fatalf("disabled Last: %v %v", got, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("stale payloads survived disabling: %v", err)
	}
	if err := off.Add(audit.Entry{Payload: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("disabled store wrote a file: %v", err)
	}
}

func TestGateStoresExactPayloadOnlyWhenReviewOn(t *testing.T) {
	text := "token password=" + secret + " " + email
	for _, enabled := range []bool{false, true} {
		g, inner := newGate(t, t.TempDir(), enabled)
		if _, err := g.Ask(context.Background(), jev.Request{QuestionSetID: "q", State: text}); err != nil {
			t.Fatal(err)
		}
		got, err := (&audit.Review{Path: g.ReviewPath, Enabled: true}).Last(0)
		if err != nil {
			t.Fatal(err)
		}
		if !enabled {
			if len(got) != 0 {
				t.Fatalf("stored while off: %+v", got)
			}
			continue
		}
		if len(got) != 1 || got[0].Payload != inner.sent[0].State {
			t.Fatalf("stored payload differs from what was sent: %+v vs %q", got, inner.sent[0].State)
		}
		if strings.Contains(got[0].Payload, secret) || strings.Contains(got[0].Payload, email) {
			t.Errorf("stored payload is not redacted: %q", got[0].Payload)
		}
	}
}

func TestGateNeverSendBlocksBeforeAuditAndReview(t *testing.T) {
	for _, subject := range []string{"cat .env.local", "cd app && cat .env", "/project/secrets/private.txt"} {
		t.Run(subject, func(t *testing.T) {
			g, inner := newGate(t, t.TempDir(), true)
			ctx := audit.WithSubjects(context.Background(), "outer command")
			ctx = audit.WithSubjects(ctx, subject)
			_, err := g.Ask(ctx, jev.Request{State: "private output"})
			if err == nil || !strings.Contains(err.Error(), "never_send") || len(inner.sent) != 0 {
				t.Fatalf("blocked source reached transport: %v, %+v", err, inner.sent)
			}
			for _, path := range []string{g.Log.Path, g.ReviewPath} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("blocked send wrote %s: %v", path, err)
				}
			}
		})
	}
}
