package enrollment

import "testing"

func TestEditedAgentCannotReuseValidationProof(t *testing.T) {
	agent := Agent{ID: "one", Via: Runtime, Runtime: "codex", Model: "m", Roles: []string{"implementer"}, Rubric: "work", Tools: &ToolPolicy{Auto: true}}
	agent.validated = agent.validationKey()
	roster := Roster{Version: 1, Agents: []Agent{agent}}
	reach := Reach{Driver: "cli", Runtimes: map[string]RuntimeCapability{"codex": {Write: true}}}
	req := Requirement{Role: "implementer", Write: true}
	if got := Eligible(DefaultPolicy(), roster, reach, req); len(got) != 1 {
		t.Fatalf("valid agent refused: %v", got)
	}
	roster.Agents[0].Tools.Auto = false
	if got := Eligible(DefaultPolicy(), roster, reach, req); len(got) != 0 {
		t.Fatalf("edited invalid tools accepted: %v", got)
	}
	roster.Agents[0].Tools.Auto = true
	roster.Agents[0].RuntimeArgs = "--model override"
	if got := Eligible(DefaultPolicy(), roster, reach, req); len(got) != 0 {
		t.Fatalf("edited invalid arguments accepted: %v", got)
	}
}
