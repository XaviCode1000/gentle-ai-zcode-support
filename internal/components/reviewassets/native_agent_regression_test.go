package reviewassets

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// TestNativeAgentRenderStaysStableForExistingRuntimes pins the rendered
// native agents and their target directory for runtimes that already shipped
// them, so adding another runtime cannot change their output. Update a digest
// only when that runtime's agent assets or rendering intentionally change.
func TestNativeAgentRenderStaysStableForExistingRuntimes(t *testing.T) {
	t.Parallel()

	home := filepath.FromSlash("/home/user")
	cases := []struct {
		agent      model.AgentID
		dir        string
		wantDigest string
	}{
		{model.AgentClaudeCode, filepath.Join(home, ".claude", "agents"), "sha256:b2cb09b059bfb8f985ac654c6d0149d27b9bd67d610f690b3cec310b338e2b05"},
		{model.AgentCursor, filepath.Join(home, ".cursor", "agents"), "sha256:42ecb0185e9ae6b89d744c17092c8716030e6246cb8ac14d0e09c1055054ec7f"},
		{model.AgentKiroIDE, filepath.Join(home, ".kiro", "agents"), "sha256:9c77aad65d788632676be8b48c3fa6c00c0ff5984763f1c6b34e1533751d62b9"},
	}
	for _, tc := range cases {
		t.Run(string(tc.agent), func(t *testing.T) {
			t.Parallel()

			adapter, err := agents.NewAdapter(tc.agent)
			if err != nil {
				t.Fatal(err)
			}
			if got := adapter.SubAgentsDir(home); got != tc.dir {
				t.Fatalf("SubAgentsDir() = %q, want %q", got, tc.dir)
			}
			sum := sha256.New()
			for _, name := range NativeAgentManifest[tc.agent] {
				content, err := renderNativeAgent(adapter, name, InstallOptions{})
				if err != nil {
					t.Fatal(err)
				}
				fmt.Fprintf(sum, "%s\x00%s\x00", name, content)
			}
			if got := fmt.Sprintf("sha256:%x", sum.Sum(nil)); got != tc.wantDigest {
				t.Fatalf("rendered native agents digest = %q, want %q", got, tc.wantDigest)
			}
		})
	}
}

// TestZcodeModelLineRendering pins the {{ZCODE_MODEL}} replacement semantics:
// no assignment and "inherit" omit the whole frontmatter model line (the
// subagent follows the primary agent's model), while any other value is a
// literal ZCode model id written verbatim. Roles without their own key fall
// back to the "default" assignment.
func TestZcodeModelLineRendering(t *testing.T) {
	t.Parallel()

	adapter, err := agents.NewAdapter(model.AgentZcode)
	if err != nil {
		t.Fatal(err)
	}
	const name = "jd-judge-a.md"
	cases := []struct {
		name        string
		assignments map[string]string
		wantModel   string // full frontmatter line; empty = the line must be absent
	}{
		{"no assignments", nil, ""},
		{"inherit assignment", map[string]string{"default": model.ZcodeModelInherit}, ""},
		{"empty assignment", map[string]string{"default": ""}, ""},
		{"default fallback", map[string]string{"default": "glm-x"}, "model: glm-x"},
		{"literal id", map[string]string{"jd-judge-a": "account:zai-start-plan/GLM-5.3-Flash"}, "model: account:zai-start-plan/GLM-5.3-Flash"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			content, err := renderNativeAgent(adapter, name, InstallOptions{ZcodeModelAssignments: tc.assignments})
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(content, "{{ZCODE_MODEL}}") {
				t.Fatalf("unreplaced ZCODE_MODEL placeholder in output:\n%s", content)
			}
			hasLine := strings.Contains(content, "\nmodel: ") || strings.HasPrefix(content, "model: ")
			if tc.wantModel == "" && hasLine {
				t.Fatalf("expected no model line in output:\n%s", content)
			}
			if tc.wantModel != "" && !strings.Contains(content, tc.wantModel+"\n") {
				t.Fatalf("expected %q line in output:\n%s", tc.wantModel, content)
			}
		})
	}
}
