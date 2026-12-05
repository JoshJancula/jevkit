package enrollment

import "slices"

// RuntimeSpec describes controls shared by enrollment, discovery and execution.
type RuntimeSpec struct {
	Binary, ResumeFlag                          string
	ReadOnly, NamedAgent, ToolPolicy            bool
	ReservedFlags, ConfigFlags, PermissionFlags string
}

var runtimeNames = []string{"codex", "claude", "cursor", "opencode", "antigravity"}
var runtimeSpecs = map[string]RuntimeSpec{
	"codex":       {Binary: "codex", ResumeFlag: "resume", ReadOnly: true, NamedAgent: false, ToolPolicy: true, ReservedFlags: "--model -m --json --output-last-message -o --output-schema --cd -C --last --all --fork", ConfigFlags: "--config -c --profile -p", PermissionFlags: "--sandbox -s --full-auto --dangerously-bypass-approvals-and-sandbox --yolo --ask-for-approval -a"},
	"claude":      {Binary: "claude", ResumeFlag: "--resume", ReadOnly: true, NamedAgent: true, ToolPolicy: true, ReservedFlags: "--model --agent -p --print --output-format --input-format --resume -r --continue -c --session-id --fork-session --no-session-persistence --json-schema --background --bg --cloud --teleport --remote --worktree -w --cwd", ConfigFlags: "--settings --setting-sources", PermissionFlags: "--permission-mode --dangerously-skip-permissions"},
	"cursor":      {Binary: "cursor-agent", ResumeFlag: "--resume", ReadOnly: true, NamedAgent: false, ToolPolicy: false, ReservedFlags: "--model -m -p --print --output-format --resume --continue --workspace --cloud", ConfigFlags: "", PermissionFlags: "--mode --force -f --yolo --sandbox"},
	"opencode":    {Binary: "opencode", ResumeFlag: "--session", ReadOnly: false, NamedAgent: true, ToolPolicy: false, ReservedFlags: "--model -m --agent --format --session -s --continue -c --fork --command --attach --dir", ConfigFlags: "", PermissionFlags: ""},
	"antigravity": {Binary: "agy", ResumeFlag: "--conversation", ReadOnly: true, NamedAgent: true, ToolPolicy: false, ReservedFlags: "--model --agent -p --print --output-format --input-format --conversation --workspace --json-schema", ConfigFlags: "", PermissionFlags: "--mode --dangerously-skip-permissions --sandbox"},
}

func RuntimeInfo(name string) (RuntimeSpec, bool) { spec, ok := runtimeSpecs[name]; return spec, ok }
func RuntimeNames() []string                      { return slices.Clone(runtimeNames) }
