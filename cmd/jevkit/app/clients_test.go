package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/JoshJancula/jevkit/cmd/jevkit/internal/testkit"
	"github.com/JoshJancula/jevkit/internal/jev"
)

func TestJevClientWithoutPersistedBreakerUsesRealFixture(t *testing.T) {
	a := testkit.NewApp(t)
	a.NewJev = nil
	fixtures := t.TempDir()
	if err := os.WriteFile(filepath.Join(fixtures, "no-breaker.json"), []byte(`{"model":"jev-latest","answers":{"ok":{"noul":1}},"usage":{"input_tokens":1,"output_tokens":1}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	client := a.JevClient(jev.Config{Model: jev.DefaultModel, Transport: jev.TransportFixture, FixtureDir: fixtures}, nil)
	response, err := client.Ask(context.Background(), jev.Request{QuestionSetID: "no-breaker", State: "fixture", Questions: map[string]jev.Question{"ok": jev.NoulQuestion{Instructions: "Is the fixture available?"}}})
	if err != nil || response == nil {
		t.Fatalf("fixture client failed: %+v, %v", response, err)
	}
	if answer, ok := response.Answers["ok"].(jev.NoulAnswer); !ok || answer.Noul != 1 {
		t.Fatalf("unexpected answer: %+v", response.Answers)
	}
}
