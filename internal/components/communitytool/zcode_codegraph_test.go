package communitytool

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeZCodeHomeWithConfig(t *testing.T, home, configContent string) string {
	t.Helper()
	path := filepath.Join(home, ".zcode", "cli", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if configContent != "" {
		if err := os.WriteFile(path, []byte(configContent), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestReconcileZcodeCodeGraphWritesCanonicalEntry(t *testing.T) {
	home := t.TempDir()
	path := writeZCodeHomeWithConfig(t, home, `{"mcp":{"servers":{"context7":{"command":"npx"}}},"hooks":{"enabled":true}}`)

	if !NeedsZcodeCodeGraphReconcile(home) {
		t.Fatal("NeedsZcodeCodeGraphReconcile() = false, want true when no codegraph wiring exists")
	}

	result, err := ReconcileZcodeCodeGraph(home)
	if err != nil {
		t.Fatalf("ReconcileZcodeCodeGraph() error = %v", err)
	}
	if !result.Changed {
		t.Fatal("ReconcileZcodeCodeGraph() changed = false, want true")
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("merged config is not JSON: %v", err)
	}
	if !reflect.DeepEqual(cfg["hooks"], map[string]any{"enabled": true}) {
		t.Fatalf("hooks state destroyed: %v", cfg["hooks"])
	}
	servers := cfg["mcp"].(map[string]any)["servers"].(map[string]any)
	entry, ok := servers["codegraph"].(map[string]any)
	if !ok {
		t.Fatalf("codegraph entry missing: %v", servers)
	}
	if entry["command"] != "codegraph" {
		t.Fatalf("codegraph command = %v, want canonical %q", entry["command"], "codegraph")
	}
	if got := entry["args"].([]any); len(got) != 2 || got[0] != "serve" || got[1] != "--mcp" {
		t.Fatalf("codegraph args = %v, want [serve --mcp]", got)
	}
	if _, ok := servers["context7"]; !ok {
		t.Fatalf("user server context7 destroyed: %v", servers)
	}

	if NeedsZcodeCodeGraphReconcile(home) {
		t.Fatal("NeedsZcodeCodeGraphReconcile() = true after reconcile, want false")
	}
}

func TestReconcileZcodeCodeGraphSkipsUserOwnedWiring(t *testing.T) {
	home := t.TempDir()
	base := `{"mcp":{"servers":{"codegraph":{"command":"/opt/mise/shims/codegraph","args":["serve","--mcp"]}}}}`
	path := writeZCodeHomeWithConfig(t, home, base)

	if NeedsZcodeCodeGraphReconcile(home) {
		t.Fatal("NeedsZcodeCodeGraphReconcile() = true, want false: an existing codegraph entry is wiring regardless of its command spelling")
	}

	result, err := ReconcileZcodeCodeGraph(home)
	if err != nil {
		t.Fatalf("ReconcileZcodeCodeGraph() error = %v", err)
	}
	if result.Changed {
		t.Fatal("ReconcileZcodeCodeGraph() changed = true, want false: user-owned wiring must not be rewritten")
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != base {
		t.Fatalf("user-owned config modified:\n%s", raw)
	}
}

func TestReconcileZcodeCodeGraphRefusesMalformedConfig(t *testing.T) {
	home := t.TempDir()
	base := "{\"mcp\":{\"servers\":{}},} // trailing comma"
	path := writeZCodeHomeWithConfig(t, home, base)

	if !NeedsZcodeCodeGraphReconcile(home) {
		t.Fatal("NeedsZcodeCodeGraphReconcile() = false, want true: malformed config still lacks canonical wiring")
	}

	_, err := ReconcileZcodeCodeGraph(home)
	if err == nil {
		t.Fatal("ReconcileZcodeCodeGraph() error = nil, want refusal on malformed user config")
	}
	if !strings.Contains(err.Error(), "refuse to merge") {
		t.Fatalf("ReconcileZcodeCodeGraph() error = %v, want a refusal naming the file", err)
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != base {
		t.Fatalf("refused reconcile modified the file:\n%s", raw)
	}
}
