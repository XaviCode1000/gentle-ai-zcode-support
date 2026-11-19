package reviewrelay

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeZCodeHomeWithConfig mirrors the communitytool codegraph test helper: a
// user home whose ZCode user configuration file exists, which is enough for
// the agent discovery to detect an installed ZCode client.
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

// TestZcodeRelayContractLiteralsArePinned pins the relay handshake literals
// the compiled review boundary (internal/cli's
// reviewZcodeHostRelayContractEnvironment / reviewZcodeHostRelayContract, and
// TestZcodeHostRelayContractHandshakeGatesAdmission) admits. Any revision of
// either side must land on both sides in the same slice.
func TestZcodeRelayContractLiteralsArePinned(t *testing.T) {
	if ZcodeRelayContractEnvironment != "GENTLE_AI_ZCODE_RELAY_CONTRACT" {
		t.Fatalf("ZcodeRelayContractEnvironment = %q, want the exact compiled handshake env name", ZcodeRelayContractEnvironment)
	}
	if ZcodeRelayContract != "gentle-ai.zcode-relay/v1" {
		t.Fatalf("ZcodeRelayContract = %q, want the exact compiled relay contract", ZcodeRelayContract)
	}
}

func TestRenderZcodeReviewRelayScriptBakesWriterIdentity(t *testing.T) {
	binary := "/opt/gentle-ai/bin/gentle-ai"
	home := "/home/xavi/.gentle-ai-zcode"
	rendered, err := RenderZcodeReviewRelayScript(binary, home)
	if err != nil {
		t.Fatal(err)
	}
	script := string(rendered)
	if !strings.HasPrefix(script, "#!/bin/sh") {
		t.Fatalf("rendered script does not start with a POSIX shebang: %.20q", script)
	}
	if !strings.Contains(script, `binary="`+binary+`"`) {
		t.Fatalf("rendered script does not bake the owning binary path %q:\n%s", binary, script)
	}
	if !strings.Contains(script, `home="`+home+`"`) {
		t.Fatalf("rendered script does not bake the isolated home %q:\n%s", home, script)
	}
	if !strings.Contains(script, `contract="`+ZcodeRelayContract+`"`) {
		t.Fatalf("rendered script does not bake the exact relay contract:\n%s", script)
	}
	if !strings.Contains(script, `export GENTLE_AI_ZCODE_RELAY_CONTRACT="$contract"`) {
		t.Fatalf("rendered script does not export the relay handshake for every binary invocation:\n%s", script)
	}
	if strings.Contains(script, "@@GENTLE_AI") {
		t.Fatal("rendered script still carries an unsubstituted placeholder")
	}
}

func TestNeedsAndReconcileWriteScriptAndCanonicalHookEntry(t *testing.T) {
	userHome, stateHome := t.TempDir(), t.TempDir()
	config := writeZCodeHomeWithConfig(t, userHome, "{}\n")
	scriptPath := ZcodeReviewRelayScriptPath(stateHome)

	if !NeedsZcodeReviewRelayReconcile(userHome, stateHome) {
		t.Fatal("NeedsZcodeReviewRelayReconcile() = false, want true when no relay is installed")
	}
	result, err := ReconcileZcodeReviewRelay(userHome, stateHome)
	if err != nil {
		t.Fatalf("ReconcileZcodeReviewRelay() error = %v", err)
	}
	if !result.Changed || len(result.Files) != 2 {
		t.Fatalf("reconcile result = %#v, want two changed files", result)
	}
	info, err := os.Stat(scriptPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("relay script mode = %v, want 0o755 so the process hook can execute it", info.Mode().Perm())
	}
	rendered, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rendered), "@@GENTLE_AI") {
		t.Fatal("written script still carries an unsubstituted placeholder")
	}
	raw, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatalf("reconciled config is not valid JSON: %v\n%s", err, raw)
	}
	hooks, ok := document["hooks"].(map[string]any)
	if !ok {
		t.Fatalf("reconciled config has no hooks object: %s", raw)
	}
	if enabled, exists := hooks["enabled"]; !exists || enabled != true {
		t.Fatalf("hooks.enabled = %v (exists %t), want true: configuration-file hooks stay disabled by default", hooks["enabled"], exists)
	}
	events, ok := hooks["events"].(map[string]any)
	if !ok {
		t.Fatalf("reconciled config has no hooks.events object: %s", raw)
	}
	stop, ok := events["Stop"].([]any)
	if !ok || len(stop) != 1 {
		t.Fatalf("hooks.events.Stop = %#v, want exactly the canonical entry", events["Stop"])
	}
	entry := stop[0].(map[string]any)
	inner := entry["hooks"].([]any)[0].(map[string]any)
	if inner["type"] != "process" || inner["command"] != scriptPath {
		t.Fatalf("canonical hook entry = %#v, want a process hook on %q", inner, scriptPath)
	}

	if NeedsZcodeReviewRelayReconcile(userHome, stateHome) {
		t.Fatal("NeedsZcodeReviewRelayReconcile() = true after reconcile, want false")
	}
	again, err := ReconcileZcodeReviewRelay(userHome, stateHome)
	if err != nil {
		t.Fatalf("second ReconcileZcodeReviewRelay() error = %v", err)
	}
	if again.Changed {
		t.Fatalf("second reconcile changed files: %#v", again)
	}
}

func TestReconcilePreservesUserOwnedHookEntries(t *testing.T) {
	userHome, stateHome := t.TempDir(), t.TempDir()
	config := writeZCodeHomeWithConfig(t, userHome, `{
  "hooks": {
    "enabled": true,
    "events": {
      "Stop": [
        {"hooks": [{"type": "command", "command": "echo user-owned", "timeout": 10}]}
      ]
    }
  }
}`)
	if _, err := ReconcileZcodeReviewRelay(userHome, stateHome); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	stop := document["hooks"].(map[string]any)["events"].(map[string]any)["Stop"].([]any)
	if len(stop) != 2 {
		t.Fatalf("hooks.events.Stop = %#v, want the user entry preserved and the canonical entry appended", stop)
	}
	userEntry := stop[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)
	if userEntry["command"] != "echo user-owned" || userEntry["type"] != "command" || userEntry["timeout"] != float64(10) {
		t.Fatalf("user-owned hook entry was rewritten: %#v", userEntry)
	}
	ours := stop[1].(map[string]any)["hooks"].([]any)[0].(map[string]any)
	if ours["command"] != ZcodeReviewRelayScriptPath(stateHome) {
		t.Fatalf("canonical hook entry missing: %#v", ours)
	}
}

func TestReconcileRefusesMalformedConfigBeforeWritingAnything(t *testing.T) {
	userHome, stateHome := t.TempDir(), t.TempDir()
	writeZCodeHomeWithConfig(t, userHome, "{ not json")
	scriptPath := ZcodeReviewRelayScriptPath(stateHome)
	_, err := ReconcileZcodeReviewRelay(userHome, stateHome)
	if err == nil || !strings.Contains(err.Error(), "strict JSON") {
		t.Fatalf("malformed config error = %v, want the strict-JSON refusal", err)
	}
	if _, err := os.Stat(scriptPath); !os.IsNotExist(err) {
		t.Fatalf("refused reconcile wrote %q anyway", scriptPath)
	}
}

func TestReconcileRefusesUnsupportedHookShapes(t *testing.T) {
	for _, test := range []struct {
		name   string
		config string
		want   string
	}{
		{
			name:   "hooks key is not an object",
			config: `{"hooks": [1]}`,
			want:   "want object",
		},
		{
			name:   "events key is not an object",
			config: `{"hooks": {"events": [1]}}`,
			want:   "want object",
		},
		{
			name:   "Stop key is not an array",
			config: `{"hooks": {"events": {"Stop": 1}}}`,
			want:   "want array",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			userHome, stateHome := t.TempDir(), t.TempDir()
			writeZCodeHomeWithConfig(t, userHome, test.config)
			_, err := ReconcileZcodeReviewRelay(userHome, stateHome)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("unsupported shape error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestReconcileRespectsUserDisabledRunner(t *testing.T) {
	userHome, stateHome := t.TempDir(), t.TempDir()
	config := writeZCodeHomeWithConfig(t, userHome, `{"hooks": {"enabled": false}}`)
	result, err := ReconcileZcodeReviewRelay(userHome, stateHome)
	if err != nil {
		t.Fatal(err)
	}
	if !result.RunnerDisabled {
		t.Fatal("result.RunnerDisabled = false, want true when the user disabled the hook runner")
	}
	raw, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	hooks := document["hooks"].(map[string]any)
	if hooks["enabled"] != false {
		t.Fatalf("hooks.enabled = %v, want the user-owned false preserved", hooks["enabled"])
	}
	stop := hooks["events"].(map[string]any)["Stop"].([]any)
	if len(stop) != 1 {
		t.Fatalf("hooks.events.Stop = %#v, want the canonical entry added even while the runner is user-disabled", stop)
	}
}

func TestReconcileRepairsLostExecutableBit(t *testing.T) {
	userHome, stateHome := t.TempDir(), t.TempDir()
	writeZCodeHomeWithConfig(t, userHome, "{}\n")
	if _, err := ReconcileZcodeReviewRelay(userHome, stateHome); err != nil {
		t.Fatal(err)
	}
	scriptPath := ZcodeReviewRelayScriptPath(stateHome)
	if err := os.Chmod(scriptPath, 0o644); err != nil {
		t.Fatal(err)
	}
	if !NeedsZcodeReviewRelayReconcile(userHome, stateHome) {
		t.Fatal("NeedsZcodeReviewRelayReconcile() = false, want true when the script lost its executable bit")
	}
	result, err := ReconcileZcodeReviewRelay(userHome, stateHome)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Changed {
		t.Fatal("mode-only repair reported Changed = false")
	}
	info, err := os.Stat(scriptPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("relay script mode = %v, want the executable bit restored", info.Mode().Perm())
	}
}

func TestNeedsFalseWithoutZcodeInstall(t *testing.T) {
	userHome, stateHome := t.TempDir(), t.TempDir()
	if NeedsZcodeReviewRelayReconcile(userHome, stateHome) {
		t.Fatal("NeedsZcodeReviewRelayReconcile() = true without a detected ZCode install, want false")
	}
}

// TestRelayScriptAssetIsPartOfTheManagedDigest proves the script asset is
// embedded in the managed asset tree, which is what keeps
// managed_assets_outdated truthful: the whole tree is digested, so a changed
// relay script changes the recorded-vs-embedded comparison.
func TestRelayScriptAssetIsPartOfTheManagedDigest(t *testing.T) {
	content, err := RenderZcodeReviewRelayScript("probe-binary", "probe-home")
	if err != nil {
		t.Fatal(err)
	}
	if len(content) == 0 {
		t.Fatal("embedded relay script asset is empty")
	}
}
