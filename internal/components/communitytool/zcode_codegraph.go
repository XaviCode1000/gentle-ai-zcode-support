package communitytool

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// NeedsZcodeCodeGraphReconcile reports whether a detected ZCode install
// lacks CodeGraph MCP wiring in its user configuration.
func NeedsZcodeCodeGraphReconcile(homeDir string) bool {
	reg, err := agents.NewDefaultRegistry()
	if err != nil {
		return false
	}
	if _, ok := reg.Get(model.AgentZcode); !ok {
		return false
	}
	detected := slices.ContainsFunc(agents.DiscoverSelected(reg, homeDir), func(agent agents.InstalledAgent) bool {
		return agent.ID == model.AgentZcode
	})
	if !detected {
		return false
	}
	adapter, _ := reg.Get(model.AgentZcode)
	_, configured := hasCodeGraphToolWiring(homeDir, adapter)
	return !configured
}

// ReconcileZcodeCodeGraph merges the canonical CodeGraph MCP entry into the
// nested mcp.servers key of ZCode's user configuration file. Unlike the
// OpenCode reconcile, which delegates to `codegraph install --target
// opencode`, CodeGraph ships no zcode target, so the writer is local. An
// existing entry (user-owned or previously reconciled) is never modified;
// only an absent entry is added. A malformed or comment-bearing user config
// is refused rather than degraded: the file holds non-MCP state.
func ReconcileZcodeCodeGraph(homeDir string) (GuidanceInjectionResult, error) {
	if !NeedsZcodeCodeGraphReconcile(homeDir) {
		return GuidanceInjectionResult{}, nil
	}
	reg, err := agents.NewDefaultRegistry()
	if err != nil {
		return GuidanceInjectionResult{}, err
	}
	adapter, ok := reg.Get(model.AgentZcode)
	if !ok {
		return GuidanceInjectionResult{}, fmt.Errorf("zcode adapter missing from registry")
	}
	path := adapter.MCPConfigPath(homeDir, "codegraph")

	base, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return GuidanceInjectionResult{}, fmt.Errorf("read zcode user config %q: %w", path, err)
	}
	if len(bytes.TrimSpace(base)) > 0 {
		if _, err := filemerge.DecodeStrictJSONObject(base); err != nil {
			return GuidanceInjectionResult{}, fmt.Errorf("refuse to merge %q: not a strict JSON object; resolve comments or malformed JSON manually and retry: %w", path, err)
		}
	}

	overlay, err := json.Marshal(map[string]any{
		"mcp": map[string]any{
			"servers": map[string]any{
				"codegraph": map[string]any{
					"command": "codegraph",
					"args":    []string{"serve", "--mcp"},
				},
			},
		},
	})
	if err != nil {
		return GuidanceInjectionResult{}, fmt.Errorf("marshal codegraph nested overlay: %w", err)
	}

	merged, err := filemerge.MergeJSONObjectsForPath(path, base, overlay)
	if err != nil {
		return GuidanceInjectionResult{}, fmt.Errorf("merge codegraph into zcode user config: %w", err)
	}
	write, err := filemerge.WriteFileAtomic(path, merged, filemerge.ExistingFileMode(path, 0o644))
	if err != nil {
		return GuidanceInjectionResult{}, fmt.Errorf("write zcode user config %q: %w", path, err)
	}
	if !write.Changed {
		return GuidanceInjectionResult{}, nil
	}
	return GuidanceInjectionResult{Changed: true, Files: []string{path}}, nil
}
