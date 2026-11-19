// Package zcode implements the gentle-ai adapter for ZCode (z.ai), a desktop
// coding agent that reads user-level configuration from ~/.zcode.
package zcode

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// LookPathOverride allows tests to stub binary discovery.
var LookPathOverride = exec.LookPath

type statResult struct {
	isDir bool
	err   error
}

// Adapter integrates ZCode with the gentle-ai ecosystem. ZCode reads its
// global system prompt from ~/.zcode/AGENTS.md, user skills and commands from
// ~/.agents, and user MCP servers from ~/.agents/mcp.json.
type Adapter struct {
	lookPath func(string) (string, error)
	statPath func(string) statResult
}

// NewAdapter returns a ZCode adapter using the real filesystem lookups.
func NewAdapter() *Adapter {
	return &Adapter{
		lookPath: LookPathOverride,
		statPath: defaultStat,
	}
}

// --- Identity ---

func (a *Adapter) Agent() model.AgentID {
	return model.AgentZcode
}

func (a *Adapter) Tier() model.SupportTier {
	return model.TierFull
}

// --- Detection ---

func (a *Adapter) Detect(_ context.Context, homeDir string) (bool, string, string, bool, error) {
	configPath := ConfigPath(homeDir)

	binaryPath, err := a.lookPath("zcode")
	installed := err == nil

	stat := a.statPath(configPath)
	if stat.err != nil {
		if os.IsNotExist(stat.err) {
			return installed, binaryPath, configPath, false, nil
		}
		return false, "", "", false, stat.err
	}

	return installed, binaryPath, configPath, stat.isDir, nil
}

// --- Installation ---

func (a *Adapter) CapabilityManifest() capabilitymanifest.AgentCapabilityManifest {
	return capabilitymanifest.MustForAgent(model.AgentZcode)
}

func (a *Adapter) InstallCommand(_ system.PlatformProfile) ([][]string, error) {
	return nil, AgentNotInstallableError{Agent: a.Agent()}
}

// --- Config paths ---

func (a *Adapter) GlobalConfigDir(homeDir string) string {
	return ConfigPath(homeDir)
}

func (a *Adapter) SystemPromptDir(homeDir string) string {
	return ConfigPath(homeDir)
}

func (a *Adapter) SystemPromptFile(homeDir string) string {
	return filepath.Join(ConfigPath(homeDir), "AGENTS.md")
}

// SkillsDir returns the user skills root ZCode loads at session start. ZCode
// reads skills from the cross-agent ~/.agents/skills directory, not from
// ~/.zcode.
func (a *Adapter) SkillsDir(homeDir string) string {
	return filepath.Join(homeDir, ".agents", "skills")
}

// SettingsPath returns ZCode's user configuration file
// (~/.zcode/cli/config.json), which holds MCP servers (nested mcp.servers),
// hooks, and plugin enable/disable state.
func (a *Adapter) SettingsPath(homeDir string) string {
	return filepath.Join(ConfigPath(homeDir), "cli", "config.json")
}

// --- Config strategies ---

func (a *Adapter) SystemPromptStrategy() model.SystemPromptStrategy {
	return model.StrategyMarkdownSections
}

func (a *Adapter) MCPStrategy() model.MCPStrategy {
	return model.StrategyMergeIntoUserConfig
}

// --- MCP ---

// MCPConfigPath returns ZCode's user configuration file, whose nested
// mcp.servers key is the primary user-scope MCP registry. ZCode only falls
// back to the cross-agent ~/.agents/mcp.json when that scope holds no
// servers, so managed servers must live in the primary file.
func (a *Adapter) MCPConfigPath(homeDir string, _ string) string {
	return a.SettingsPath(homeDir)
}

// --- Optional capabilities ---

func (a *Adapter) SupportsOutputStyles() bool {
	return a.CapabilityManifest().Features.OutputStyles
}

func (a *Adapter) OutputStyleDir(_ string) string {
	return ""
}

func (a *Adapter) SupportsSlashCommands() bool {
	return a.CapabilityManifest().Features.SlashCommands
}

// CommandsDir returns the user commands root ZCode loads. ZCode reads
// slash commands from the cross-agent ~/.agents/commands directory.
func (a *Adapter) CommandsDir(homeDir string) string {
	return filepath.Join(homeDir, ".agents", "commands")
}

func (a *Adapter) SupportsSubAgents() bool {
	return a.CapabilityManifest().Features.FileSubAgents
}

func (a *Adapter) SubAgentsDir(homeDir string) string {
	return filepath.Join(ConfigPath(homeDir), "agents")
}

func (a *Adapter) EmbeddedSubAgentsDir() string {
	return "zcode/agents"
}

func (a *Adapter) SupportsSkills() bool {
	return a.CapabilityManifest().Features.Skills
}

func (a *Adapter) SupportsSystemPrompt() bool {
	return a.CapabilityManifest().Features.SystemPrompt
}

func (a *Adapter) SupportsMCP() bool {
	return a.CapabilityManifest().Features.MCP
}

func defaultStat(path string) statResult {
	info, err := os.Stat(path)
	if err != nil {
		return statResult{err: err}
	}

	return statResult{isDir: info.IsDir()}
}

// ConfigPath returns the ZCode global configuration directory for homeDir.
func ConfigPath(homeDir string) string {
	return filepath.Join(homeDir, ".zcode")
}

// ZcodeModelID resolves a ZCode model assignment for the `model:` key of a
// subagent frontmatter. "" and "inherit" return "" so the installer omits the
// frontmatter model line entirely and the subagent follows the primary
// agent's model; any other value is a literal ZCode model id (model ids are
// account/plan dependent) and passes through verbatim.
func (a *Adapter) ZcodeModelID(assignment string) string {
	if assignment == "" || assignment == model.ZcodeModelInherit {
		return ""
	}
	return assignment
}

// AgentNotInstallableError reports that ZCode must be installed manually
// before Gentle AI can configure it.
type AgentNotInstallableError struct {
	Agent model.AgentID
}

func (e AgentNotInstallableError) Error() string {
	return fmt.Sprintf("agent %q must be installed manually before Gentle AI can configure it", e.Agent)
}
