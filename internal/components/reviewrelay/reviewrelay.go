// Package reviewrelay reconciles the ZCode review-relay Stop-hook host: the
// binary-owned hook that relays the Go-materialized reviewer prompts of the
// zcode_host_relay transport into a live ZCode session and submits the
// session's raw reviewer bytes back through the exact --input bindings the
// compiled review boundary admits.
//
// The component owns two managed artifacts. The hook script is rendered from
// the embedded zcode/hooks/review-relay.sh asset with the owning binary path
// and the isolated state home baked in, written under the state home, and is
// part of the embedded managed-asset tree, so a changed script shifts the
// managed digest the review boundary's managed_assets_outdated check compares.
// The canonical hook entry is merged into the hooks key of the ZCode user
// configuration (~/.zcode/cli/config.json) with hooks.enabled enabled:
// configuration-file hooks are disabled by default, so the canonical entry
// cannot run without it. User-owned hook entries of any shape are never
// rewritten, and a malformed or comment-bearing configuration is refused
// rather than degraded, mirroring the reconciled ZCode config strategies.
//
// No capture or admission decision lives here: the script and this component
// only relay what the Go ledger issues, and every failure path stays
// fail-closed.
package reviewrelay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	// ZcodeRelayContractEnvironment is the exact relay handshake environment
	// variable name the compiled review boundary (internal/cli's
	// reviewZcodeHostRelayContractEnvironment) gates admission on. The
	// rendered hook script exports it for every binary invocation it relays.
	ZcodeRelayContractEnvironment = "GENTLE_AI_ZCODE_RELAY_CONTRACT"

	// ZcodeRelayContract is the exact relay contract value the compiled
	// review boundary (internal/cli's reviewZcodeHostRelayContract) admits.
	// Any revision must land on both sides in the same slice.
	ZcodeRelayContract = "gentle-ai.zcode-relay/v1"

	reviewRelayScriptAsset = "zcode/hooks/review-relay.sh"

	binaryPlaceholder   = "@@GENTLE_AI_BINARY@@"
	homePlaceholder     = "@@GENTLE_AI_HOME@@"
	contractPlaceholder = "@@GENTLE_AI_CONTRACT@@"

	relayHookEvent      = "Stop"
	relayHookTimeoutMs  = 60000
	relayHookStatusText = "gentle-ai review relay"
)

// ZcodeReviewRelayResult reports what one reconcile landed.
type ZcodeReviewRelayResult struct {
	// Changed reports whether any managed file was written or repaired.
	Changed bool
	// Files lists every file this reconcile wrote or repaired.
	Files []string
	// RunnerDisabled is true when the canonical entry was added while the
	// user's hooks.enabled is explicitly false: the entry stays dormant until
	// the user re-enables the hook runner, and the reconcile never flips that
	// user-owned switch back on.
	RunnerDisabled bool
}

// ZcodeReviewRelayScriptPath returns the state-home path the rendered hook
// script is written to. The canonical hook entry runs exactly this path.
func ZcodeReviewRelayScriptPath(stateHome string) string {
	return filepath.Join(stateHome, "zcode-relay", "review-relay.sh")
}

// RenderZcodeReviewRelayScript renders the embedded hook script asset with
// the owning binary path, the isolated state home, and the relay contract
// baked in. The rendered bytes are the drift oracle: a script on disk whose
// bytes differ from the current render needs a reconcile.
func RenderZcodeReviewRelayScript(binaryPath, stateHome string) ([]byte, error) {
	asset, err := assets.Read(reviewRelayScriptAsset)
	if err != nil {
		return nil, fmt.Errorf("read embedded review-relay script asset: %w", err)
	}
	rendered := strings.ReplaceAll(asset, binaryPlaceholder, binaryPath)
	rendered = strings.ReplaceAll(rendered, homePlaceholder, stateHome)
	rendered = strings.ReplaceAll(rendered, contractPlaceholder, ZcodeRelayContract)
	for _, placeholder := range []string{binaryPlaceholder, homePlaceholder, contractPlaceholder} {
		if strings.Contains(rendered, placeholder) {
			return nil, fmt.Errorf("rendered review-relay script still carries placeholder %q", placeholder)
		}
	}
	return []byte(rendered), nil
}

// NeedsZcodeReviewRelayReconcile reports whether a detected ZCode install
// lacks a current review relay: the hook script is missing, drifted from the
// current render (including an owning binary path or state home that no
// longer match the running writer, or a lost executable bit), or the
// canonical hooks entry is absent. An unreadable or malformed hook
// configuration also needs a reconcile, so Reconcile can refuse it loudly
// instead of skipping a broken file silently.
func NeedsZcodeReviewRelayReconcile(userHome, stateHome string) bool {
	if !zcodeDetected(userHome) {
		return false
	}
	binaryPath, err := os.Executable()
	if err != nil {
		return false
	}
	rendered, err := RenderZcodeReviewRelayScript(binaryPath, stateHome)
	if err != nil {
		return false
	}
	scriptPath := ZcodeReviewRelayScriptPath(stateHome)
	info, statErr := os.Stat(scriptPath)
	existing, readErr := os.ReadFile(scriptPath)
	scriptConfigured := statErr == nil && info.Mode().IsRegular() &&
		info.Mode().Perm() == 0o755 && readErr == nil && bytes.Equal(existing, rendered)
	if !scriptConfigured {
		return true
	}
	entryPresent, err := zcodeRelayHookEntryPresent(userHome, scriptPath)
	if err != nil {
		return true
	}
	return !entryPresent
}

// ReconcileZcodeReviewRelay brings the review relay current: it writes the
// rendered hook script (owning the 0o755 mode outright, so a lost executable
// bit is repaired), then merges the canonical Stop entry into the hooks key
// of the ZCode user configuration. The configuration is validated before any
// write, so a refusal leaves zero changes behind. User-owned hook entries and
// an explicit hooks.enabled=false are never rewritten.
func ReconcileZcodeReviewRelay(userHome, stateHome string) (ZcodeReviewRelayResult, error) {
	if !NeedsZcodeReviewRelayReconcile(userHome, stateHome) {
		return ZcodeReviewRelayResult{}, nil
	}
	binaryPath, err := os.Executable()
	if err != nil {
		return ZcodeReviewRelayResult{}, fmt.Errorf("resolve owning binary path: %w", err)
	}
	rendered, err := RenderZcodeReviewRelayScript(binaryPath, stateHome)
	if err != nil {
		return ZcodeReviewRelayResult{}, err
	}
	scriptPath := ZcodeReviewRelayScriptPath(stateHome)

	configPath, err := zcodeUserConfigPath(userHome)
	if err != nil {
		return ZcodeReviewRelayResult{}, err
	}
	// Validate the configuration before any write, so a refusal leaves zero
	// changes behind and the script is never rendered into a home whose hook
	// configuration cannot be merged.
	root, err := decodeZcodeHookConfig(configPath)
	if err != nil {
		return ZcodeReviewRelayResult{}, err
	}
	entryPresent, err := hookEntryPresent(root, scriptPath)
	if err != nil {
		return ZcodeReviewRelayResult{}, err
	}

	result := ZcodeReviewRelayResult{}
	write, err := filemerge.WriteFileAtomicMode(scriptPath, rendered, 0o755)
	if err != nil {
		return ZcodeReviewRelayResult{}, fmt.Errorf("write review-relay hook script %q: %w", scriptPath, err)
	}
	if write.Changed {
		result.Changed = true
		result.Files = append(result.Files, scriptPath)
	}
	if entryPresent {
		return result, nil
	}

	runnerDisabled, merged, err := mergeRelayHookEntry(root, configPath, scriptPath)
	if err != nil {
		return ZcodeReviewRelayResult{}, err
	}
	write, err = filemerge.WriteFileAtomic(configPath, merged, filemerge.ExistingFileMode(configPath, 0o644))
	if err != nil {
		return ZcodeReviewRelayResult{}, fmt.Errorf("write zcode user config %q: %w", configPath, err)
	}
	if write.Changed {
		result.Changed = true
		result.Files = append(result.Files, configPath)
		result.RunnerDisabled = runnerDisabled
	}
	return result, nil
}

// zcodeDetected reports whether a ZCode install is detected under homeDir,
// mirroring the reconciled ZCode config strategies: no detected install means
// nothing this component manages should be written there.
func zcodeDetected(homeDir string) bool {
	reg, err := agents.NewDefaultRegistry()
	if err != nil {
		return false
	}
	if _, ok := reg.Get(model.AgentZcode); !ok {
		return false
	}
	return slices.ContainsFunc(agents.DiscoverSelected(reg, homeDir), func(agent agents.InstalledAgent) bool {
		return agent.ID == model.AgentZcode
	})
}

// zcodeUserConfigPath resolves the ZCode user configuration file through the
// registered adapter, so the canonical entry lands in the same file every
// other ZCode strategy merges into.
func zcodeUserConfigPath(userHome string) (string, error) {
	reg, err := agents.NewDefaultRegistry()
	if err != nil {
		return "", fmt.Errorf("resolve agent registry: %w", err)
	}
	adapter, ok := reg.Get(model.AgentZcode)
	if !ok {
		return "", fmt.Errorf("zcode adapter missing from registry")
	}
	return adapter.SettingsPath(userHome), nil
}

// decodeZcodeHookConfig reads and validates the hooks configuration shape. A
// missing file is an empty root; a malformed or comment-bearing file is
// refused, because the file holds non-hook state too.
func decodeZcodeHookConfig(configPath string) (map[string]any, error) {
	base, err := os.ReadFile(configPath)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("read zcode user config %q: %w", configPath, err)
	}
	var root map[string]any
	if len(bytes.TrimSpace(base)) > 0 {
		root, err = filemerge.DecodeStrictJSONObject(base)
		if err != nil {
			return nil, fmt.Errorf("refuse to merge %q: not a strict JSON object; resolve comments or malformed JSON manually and retry: %w", configPath, err)
		}
	} else {
		root = map[string]any{}
	}
	hooks, ok := root["hooks"].(map[string]any)
	if root["hooks"] != nil && !ok {
		return nil, fmt.Errorf("zcode user config %q has unsupported hooks shape: want object", configPath)
	}
	if hooks == nil {
		return root, nil
	}
	events, ok := hooks["events"].(map[string]any)
	if hooks["events"] != nil && !ok {
		return nil, fmt.Errorf("zcode user config %q has unsupported hooks.events shape: want object", configPath)
	}
	if events == nil {
		return root, nil
	}
	if stop := events[relayHookEvent]; stop != nil {
		if _, ok := stop.([]any); !ok {
			return nil, fmt.Errorf("zcode user config %q has unsupported hooks.events.%s shape: want array", configPath, relayHookEvent)
		}
	}
	return root, nil
}

// zcodeRelayHookEntryPresent reports whether the canonical Stop entry for
// scriptPath is already configured. A configuration this decoder refuses
// returns an error: Needs treats it as drifted so Reconcile names the fault
// instead of skipping it.
func zcodeRelayHookEntryPresent(userHome string, scriptPath string) (bool, error) {
	configPath, err := zcodeUserConfigPath(userHome)
	if err != nil {
		return false, err
	}
	root, err := decodeZcodeHookConfig(configPath)
	if err != nil {
		return false, err
	}
	return hookEntryPresent(root, scriptPath)
}

// hookEntryPresent walks the parsed hooks.events.Stop entries and reports
// whether any of them runs scriptPath. Entries are identified by their exact
// command, so user-owned entries of any shape are never touched.
func hookEntryPresent(root map[string]any, scriptPath string) (bool, error) {
	hooks, _ := root["hooks"].(map[string]any)
	if hooks == nil {
		return false, nil
	}
	events, _ := hooks["events"].(map[string]any)
	if events == nil {
		return false, nil
	}
	stop, ok := events[relayHookEvent].([]any)
	if !ok {
		return false, nil
	}
	for _, entry := range stop {
		entryMap, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		inner, ok := entryMap["hooks"].([]any)
		if !ok {
			continue
		}
		for _, hook := range inner {
			hookMap, ok := hook.(map[string]any)
			if !ok {
				continue
			}
			if hookMap["command"] == scriptPath {
				return true, nil
			}
		}
	}
	return false, nil
}

// mergeRelayHookEntry appends the canonical Stop entry to the parsed hooks
// configuration and enables the hook runner when it has never been configured
// (configuration-file hooks are disabled by default). An explicit
// hooks.enabled=false is user-owned and stays untouched; the caller surfaces
// it as RunnerDisabled. The merged document preserves the base document's
// top-level key order.
func mergeRelayHookEntry(root map[string]any, configPath string, scriptPath string) (bool, []byte, error) {
	hooks, ok := root["hooks"].(map[string]any)
	if !ok {
		hooks = map[string]any{}
		root["hooks"] = hooks
	}
	events, ok := hooks["events"].(map[string]any)
	if !ok {
		events = map[string]any{}
		hooks["events"] = events
	}
	stop, ok := events[relayHookEvent].([]any)
	if !ok {
		stop = []any{}
	}
	stop = append(stop, map[string]any{
		"hooks": []any{map[string]any{
			"type":          "process",
			"command":       scriptPath,
			"timeoutMs":     relayHookTimeoutMs,
			"statusMessage": relayHookStatusText,
		}},
	})
	events[relayHookEvent] = stop

	runnerDisabled := false
	if enabled, exists := hooks["enabled"]; !exists {
		hooks["enabled"] = true
	} else if enabled == false {
		runnerDisabled = true
	}
	merged, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return false, nil, fmt.Errorf("marshal merged zcode user config %q: %w", configPath, err)
	}
	return runnerDisabled, append(merged, '\n'), nil
}
