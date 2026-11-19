package zcode

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

func TestAdapterIdentityAndStrategies(t *testing.T) {
	a := NewAdapter()
	homeDir := filepath.Join(string(filepath.Separator), "tmp", "home")

	if got := a.Agent(); got != model.AgentZcode {
		t.Fatalf("Agent() = %q, want %q", got, model.AgentZcode)
	}

	if got := a.Tier(); got != model.TierFull {
		t.Fatalf("Tier() = %q, want %q", got, model.TierFull)
	}

	if got := a.SystemPromptStrategy(); got != model.StrategyMarkdownSections {
		t.Fatalf("SystemPromptStrategy() = %v, want %v", got, model.StrategyMarkdownSections)
	}

	if got := a.MCPStrategy(); got != model.StrategyMergeIntoUserConfig {
		t.Fatalf("MCPStrategy() = %v, want %v", got, model.StrategyMergeIntoUserConfig)
	}

	if !a.SupportsSystemPrompt() {
		t.Fatalf("SupportsSystemPrompt() = false, want true")
	}

	if !a.SupportsMCP() {
		t.Fatalf("SupportsMCP() = false, want true")
	}

	if a.SupportsOutputStyles() {
		t.Fatalf("SupportsOutputStyles() = true, want false because ZCode has no output-style files")
	}

	if !a.SupportsSubAgents() {
		t.Fatalf("SupportsSubAgents() = false, want true")
	}

	if !a.SupportsSlashCommands() {
		t.Fatalf("SupportsSlashCommands() = false, want true")
	}

	if got := a.SubAgentsDir(homeDir); got != filepath.Join(homeDir, ".zcode", "agents") {
		t.Fatalf("SubAgentsDir() = %q, want ~/.zcode/agents", got)
	}

	if got := a.EmbeddedSubAgentsDir(); got != "zcode/agents" {
		t.Fatalf("EmbeddedSubAgentsDir() = %q, want zcode/agents", got)
	}

	if got := a.CommandsDir(homeDir); got != filepath.Join(homeDir, ".agents", "commands") {
		t.Fatalf("CommandsDir() = %q, want ~/.agents/commands because ZCode loads cross-agent commands", got)
	}

	if got := a.SystemPromptFile(homeDir); got != filepath.Join(homeDir, ".zcode", "AGENTS.md") {
		t.Fatalf("SystemPromptFile() = %q, want ~/.zcode/AGENTS.md", got)
	}

	if got := a.OutputStyleDir(homeDir); got != "" {
		t.Fatalf("OutputStyleDir() = %q, want empty because ZCode has no output-style files", got)
	}
}

func TestAdapterCrossAgentPaths(t *testing.T) {
	a := NewAdapter()
	homeDir := filepath.Join(string(filepath.Separator), "tmp", "home")

	if got := a.SkillsDir(homeDir); got != filepath.Join(homeDir, ".agents", "skills") {
		t.Fatalf("SkillsDir() = %q, want ~/.agents/skills because ZCode loads cross-agent skills", got)
	}

	if got := a.MCPConfigPath(homeDir, "engram"); got != filepath.Join(homeDir, ".zcode", "cli", "config.json") {
		t.Fatalf("MCPConfigPath() = %q, want ~/.zcode/cli/config.json because nested mcp.servers is the primary user-scope registry", got)
	}
}

func TestInstallCommandRequiresManualInstall(t *testing.T) {
	a := NewAdapter()

	commands, err := a.InstallCommand(system.PlatformProfile{})
	if err == nil {
		t.Fatalf("InstallCommand() error = nil, want manual install error")
	}
	if commands != nil {
		t.Fatalf("InstallCommand() commands = %v, want nil", commands)
	}
	if got := err.Error(); !strings.Contains(got, "must be installed manually") {
		t.Fatalf("InstallCommand() error = %q, want actionable manual install message", got)
	}
}

func TestAdapterConfigPaths(t *testing.T) {
	a := NewAdapter()
	homeDir := filepath.Join(string(filepath.Separator), "tmp", "home")
	configDir := filepath.Join(homeDir, ".zcode")

	paths := map[string]string{
		"GlobalConfigDir": a.GlobalConfigDir(homeDir),
		"SettingsPath":    a.SettingsPath(homeDir),
	}

	if got := paths["GlobalConfigDir"]; got != configDir {
		t.Fatalf("GlobalConfigDir() = %q, want %q", got, configDir)
	}

	if got := paths["SettingsPath"]; got != filepath.Join(configDir, "cli", "config.json") {
		t.Fatalf("SettingsPath() = %q, want ~/.zcode/cli/config.json (the ZCode user configuration file)", got)
	}
}

func TestDetect(t *testing.T) {
	tests := []struct {
		name            string
		lookPathPath    string
		lookPathErr     error
		stat            statResult
		wantInstalled   bool
		wantBinaryPath  string
		wantConfigFound bool
		wantErr         bool
	}{
		{
			name:            "binary and config directory found",
			lookPathPath:    "/opt/ZCode/bin/zcode",
			stat:            statResult{isDir: true},
			wantInstalled:   true,
			wantBinaryPath:  "/opt/ZCode/bin/zcode",
			wantConfigFound: true,
		},
		{
			name:            "binary missing and config missing",
			lookPathErr:     errors.New("missing"),
			stat:            statResult{err: os.ErrNotExist},
			wantInstalled:   false,
			wantBinaryPath:  "",
			wantConfigFound: false,
		},
		{
			name:    "stat error bubbles up",
			stat:    statResult{err: errors.New("permission denied")},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &Adapter{
				lookPath: func(string) (string, error) {
					return tt.lookPathPath, tt.lookPathErr
				},
				statPath: func(string) statResult {
					return tt.stat
				},
			}
			homeDir := filepath.Join(string(filepath.Separator), "tmp", "home")

			installed, binaryPath, configPath, configFound, err := a.Detect(context.Background(), homeDir)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Detect() error = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantErr {
				return
			}

			if installed != tt.wantInstalled {
				t.Fatalf("Detect() installed = %v, want %v", installed, tt.wantInstalled)
			}

			if binaryPath != tt.wantBinaryPath {
				t.Fatalf("Detect() binaryPath = %q, want %q", binaryPath, tt.wantBinaryPath)
			}

			wantConfigPath := filepath.Join(homeDir, ".zcode")
			if configPath != wantConfigPath {
				t.Fatalf("Detect() configPath = %q, want %q", configPath, wantConfigPath)
			}

			if configFound != tt.wantConfigFound {
				t.Fatalf("Detect() configFound = %v, want %v", configFound, tt.wantConfigFound)
			}
		})
	}
}
