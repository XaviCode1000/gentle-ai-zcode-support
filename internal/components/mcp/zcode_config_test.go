package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
)

func zcodeTestAdapter(t *testing.T) agents.Adapter {
	t.Helper()
	registry, err := agents.NewDefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	adapter, ok := registry.Get("zcode")
	if !ok {
		t.Fatal("registry missing zcode adapter")
	}
	return adapter
}

func writeZCodeUserConfig(t *testing.T, home, content string) string {
	t.Helper()
	path := filepath.Join(home, ".zcode", "cli", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if content != "" {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestInjectZCodeUserConfigCreatesContext7(t *testing.T) {
	home := t.TempDir()
	path := writeZCodeUserConfig(t, home, "")

	result, err := Inject(home, home, zcodeTestAdapter(t))
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	if !result.Changed {
		t.Fatal("Inject() changed = false, want true on fresh config")
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("written config is not JSON: %v", err)
	}
	mcpObj, ok := cfg["mcp"].(map[string]any)
	if !ok {
		t.Fatalf("written config has no nested mcp object: %s", raw)
	}
	servers, ok := mcpObj["servers"].(map[string]any)
	if !ok {
		t.Fatalf("written config has no nested mcp.servers: %s", raw)
	}
	if _, ok := servers["context7"]; !ok {
		t.Fatalf("context7 missing from mcp.servers: %s", raw)
	}
}

func TestInjectZCodeUserConfigPreservesNonMCPState(t *testing.T) {
	home := t.TempDir()
	base := `{"mcp":{"servers":{"myserver":{"command":"foo","args":["bar"]}}},"hooks":{"enabled":true},"plugins":{"state":{"core":"enabled"}}}`
	path := writeZCodeUserConfig(t, home, base)

	if _, err := Inject(home, home, zcodeTestAdapter(t)); err != nil {
		t.Fatalf("Inject() error = %v", err)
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
	if !reflect.DeepEqual(cfg["plugins"], map[string]any{"state": map[string]any{"core": "enabled"}}) {
		t.Fatalf("plugins state destroyed: %v", cfg["plugins"])
	}
	servers := cfg["mcp"].(map[string]any)["servers"].(map[string]any)
	if _, ok := servers["myserver"]; !ok {
		t.Fatalf("user server myserver destroyed: %v", servers)
	}
	if _, ok := servers["context7"]; !ok {
		t.Fatalf("context7 not added: %v", servers)
	}
}

func TestInjectZCodeUserConfigPreservesUserOwnedContext7(t *testing.T) {
	home := t.TempDir()
	base := `{"mcp":{"servers":{"context7":{"command":"npx","args":["-y","user-customized"]}}},"hooks":{}}`
	path := writeZCodeUserConfig(t, home, base)

	result, err := Inject(home, home, zcodeTestAdapter(t))
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	if result.Changed {
		t.Fatal("Inject() changed = true, want false because the user owns their context7 entry")
	}

	raw, _ := os.ReadFile(path)
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	entry := cfg["mcp"].(map[string]any)["servers"].(map[string]any)["context7"].(map[string]any)
	args := entry["args"].([]any)
	if len(args) != 2 || args[1] != "user-customized" {
		t.Fatalf("user-owned context7 entry rewritten: %v", entry)
	}
}

func TestInjectZCodeUserConfigRefusesMalformedBase(t *testing.T) {
	home := t.TempDir()
	base := "{\"mcp\":{\"servers\":{}},} // trailing comma and comment"
	path := writeZCodeUserConfig(t, home, base)

	result, err := Inject(home, home, zcodeTestAdapter(t))
	if err == nil {
		t.Fatalf("Inject() error = nil, want refusal on malformed user config")
	}
	if result.Changed {
		t.Fatal("Inject() changed = true, want false: refusal must not write")
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != base {
		t.Fatalf("refused merge modified the file:\n%s", raw)
	}
}
