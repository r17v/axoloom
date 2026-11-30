package harness

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/r17v/axoloom/internal/store"
)

const (
	BeginMarker = "<!-- AXOLOOM:BEGIN -->"
	EndMarker   = "<!-- AXOLOOM:END -->"
)

type AdapterStatus struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Models        string `json:"models"`
	Detected      bool   `json:"detected"`
	DetectReason  string `json:"detect_reason"`
	Synced        bool   `json:"synced"`
	BootstrapFile string `json:"bootstrap_file"`
	ConfigFormat  string `json:"config_format"`
	ConfigSnippet string `json:"config_snippet"`
	BootCommand   string `json:"boot_command"`
}

type SyncReport struct {
	TargetDir        string          `json:"target_dir"`
	WorkDir          string          `json:"work_dir"`
	CompiledMarkdown string          `json:"compiled_markdown"`
	UpdatedFiles     []string        `json:"updated_files"`
	Adapters         []AdapterStatus `json:"adapters"`
}

func resolveAxoloomBin() string {
	binName := "axoloom"
	if runtime.GOOS == "windows" {
		binName = "axoloom.exe"
	}
	if p, err := exec.LookPath(binName); err == nil && p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil && exe != "" {
		base := strings.ToLower(filepath.Base(exe))
		if base == "axoloom" || base == "axoloom.exe" {
			return exe
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		cand := filepath.Join(home, ".local", "bin", binName)
		if _, statErr := os.Stat(cand); statErr == nil {
			return cand
		}
	}
	return binName
}

func CompileBootstrapBlock(workDir string, directives []store.Directive, projects []store.ProjectSummary) string {
	bin := resolveAxoloomBin()
	absWork, err := filepath.Abs(workDir)
	if err != nil {
		absWork = workDir
	}

	var b strings.Builder
	b.WriteString(BeginMarker + "\n")
	b.WriteString("## Axoloom Sovereign Brain & Universal Agent Directives\n\n")
	b.WriteString("This workspace is governed by **Axoloom** (unified Markdown vault, live codebase AST graph, SQL table lineage, and persistent cross-harness directives).\n\n")
	b.WriteString("### Mandatory Session Protocol (All Models & Harnesses)\n")
	b.WriteString("1. **Boot First (Zero Blind Edits):** At session start, call MCP tool `axoloom_session_boot` (or run `" + fmt.Sprintf("%s boot --dir %q", bin, absWork) + "` in the shell if MCP is unavailable) to load user directives, permanent project guardrails, latest cross-device handoffs, and active Git/doc drift.\n")
	b.WriteString("2. **Targeted 3-Hop Context:** Query `axoloom_context` (`<= 1,500 tokens`) instead of bulk-reading raw folders, and run `axoloom_blast_radius` before changing shared functions, routes, or SQL tables.\n")
	b.WriteString("3. **Cross-Agent Learning (`axoloom_remember`):** Whenever the user states a standing preference, architectural constraint, or correction, persist it immediately via `axoloom_remember` (or `" + fmt.Sprintf("%s remember --dir %q", bin, absWork) + "`) so every other AI harness inherits it automatically.\n")
	b.WriteString("4. **Session Handoff:** Record completed milestones via `axoloom_handoff_write` before ending a multi-file task.\n\n")

	if len(directives) > 0 {
		b.WriteString("### Standing User Directives & Quality Gates\n")
		for _, d := range directives {
			b.WriteString(fmt.Sprintf("- **[%s / %s] %s:** %s\n", d.Scope, d.Category, d.Title, d.Body))
		}
		b.WriteString("\n")
	}

	if len(projects) > 0 {
		b.WriteString("### Indexed Project Scopes (Single-Project Context Lock)\n")
		limit := len(projects)
		if limit > 12 {
			limit = 12
		}
		for i := 0; i < limit; i++ {
			p := projects[i]
			b.WriteString(fmt.Sprintf("- **`%s`**: %d notes, %d AST symbols, %d guardrails\n", p.Name, p.Notes, p.CodeNodes, p.Guardrails))
		}
		b.WriteString("\n")
	}

	b.WriteString(EndMarker)
	return b.String()
}

func InspectHarnesses(workDir, targetDir string, directives []store.Directive, projects []store.ProjectSummary) SyncReport {
	absWork, _ := filepath.Abs(workDir)
	if strings.TrimSpace(targetDir) == "" {
		targetDir = absWork
	}
	absTarget, _ := filepath.Abs(targetDir)
	home, _ := os.UserHomeDir()
	bin := resolveAxoloomBin()

	mcpJSONObj := map[string]any{
		"mcpServers": map[string]any{
			"axoloom": map[string]any{
				"command": bin,
				"args":    []string{"mcp", "--dir", absWork},
			},
		},
	}
	mcpJSONBytes, _ := json.MarshalIndent(mcpJSONObj, "", "  ")
	mcpJSON := string(mcpJSONBytes)

	codexTOML := fmt.Sprintf("[mcp_servers.axoloom]\ncommand = %q\nargs = [\"mcp\", \"--dir\", %q]", bin, absWork)

	openCodeObj := map[string]any{
		"$schema": "https://opencode.ai/config.json",
		"mcp": map[string]any{
			"axoloom": map[string]any{
				"type":    "local",
				"command": []string{bin, "mcp", "--dir", absWork},
				"enabled": true,
			},
		},
	}
	openCodeBytes, _ := json.MarshalIndent(openCodeObj, "", "  ")

	bootCmd := fmt.Sprintf("%s boot --dir %q", bin, absWork)

	hasBlock := func(rel string) bool {
		raw, err := os.ReadFile(filepath.Join(absTarget, rel))
		return err == nil && strings.Contains(string(raw), BeginMarker)
	}
	hasJSONKey := func(rel, key string) bool {
		raw, err := os.ReadFile(filepath.Join(absTarget, rel))
		return err == nil && strings.Contains(string(raw), key)
	}

	detect := func(bins []string, homeRels []string) (bool, string) {
		for _, b := range bins {
			if p, err := exec.LookPath(b); err == nil && p != "" {
				return true, "CLI found at " + filepath.Base(p)
			}
		}
		if home != "" {
			for _, rel := range homeRels {
				if _, err := os.Stat(filepath.Join(home, rel)); err == nil {
					return true, "Config dir ~/" + rel
				}
			}
		}
		return false, "Ready for install (config pre-generated)"
	}

	agyDet, agyWhy := detect([]string{"agy"}, []string{".gemini"})
	claudeDet, claudeWhy := detect([]string{"claude"}, []string{".claude"})
	codexDet, codexWhy := detect([]string{"codex"}, []string{".codex"})
	ocDet, ocWhy := detect([]string{"opencode"}, []string{".config/opencode", ".opencode"})
	hermesDet, hermesWhy := detect([]string{"hermes"}, []string{".hermes"})
	if !hermesDet && os.Getenv("SHELL") != "" {
		hermesDet = true
		hermesWhy = "Universal shell / CLI bridge ready"
	}
	cursorDet, cursorWhy := detect([]string{"cursor"}, []string{".cursor"})

	agentsSynced := hasBlock("AGENTS.md")
	claudeSynced := hasBlock("CLAUDE.md")
	geminiSynced := hasBlock("GEMINI.md")
	mcpSynced := hasJSONKey(".mcp.json", `"axoloom"`)

	adapters := []AdapterStatus{
		{
			ID:            "antigravity",
			Name:          "Antigravity & Gemini",
			Models:        "Gemini Pro / Flash / Multi-Agent",
			Detected:      agyDet,
			DetectReason:  agyWhy,
			Synced:        agentsSynced && geminiSynced,
			BootstrapFile: "AGENTS.md + GEMINI.md",
			ConfigFormat:  "JSON (mcpServers)",
			ConfigSnippet: mcpJSON,
			BootCommand:   bootCmd,
		},
		{
			ID:            "claude",
			Name:          "Claude Code",
			Models:        "Claude Opus / Sonnet / Haiku",
			Detected:      claudeDet,
			DetectReason:  claudeWhy,
			Synced:        claudeSynced && mcpSynced,
			BootstrapFile: "CLAUDE.md + .mcp.json",
			ConfigFormat:  "JSON (.mcp.json)",
			ConfigSnippet: mcpJSON,
			BootCommand:   bootCmd,
		},
		{
			ID:            "codex",
			Name:          "OpenAI Codex CLI",
			Models:        "GPT-5 / o-series / Codex",
			Detected:      codexDet,
			DetectReason:  codexWhy,
			Synced:        agentsSynced,
			BootstrapFile: "AGENTS.md + config.toml",
			ConfigFormat:  "TOML (config.toml)",
			ConfigSnippet: codexTOML,
			BootCommand:   bootCmd,
		},
		{
			ID:            "opencode",
			Name:          "OpenCode",
			Models:        "Multi-Provider (Anthropic, OpenAI, Local)",
			Detected:      ocDet,
			DetectReason:  ocWhy,
			Synced:        agentsSynced,
			BootstrapFile: "AGENTS.md + opencode.json",
			ConfigFormat:  "JSON (opencode.json)",
			ConfigSnippet: string(openCodeBytes),
			BootCommand:   bootCmd,
		},
		{
			ID:            "hermes",
			Name:          "Hermes & Shell / Termux Agents",
			Models:        "Hermes, Qwen, DeepSeek, Llama, CLI Agents",
			Detected:      hermesDet,
			DetectReason:  hermesWhy,
			Synced:        agentsSynced,
			BootstrapFile: "AGENTS.md + CLI boot",
			ConfigFormat:  "Shell One-Liner (Zero-MCP Fallback)",
			ConfigSnippet: bootCmd,
			BootCommand:   bootCmd,
		},
		{
			ID:            "cursor",
			Name:          "Cursor & IDE MCP Clients",
			Models:        "IDE Multi-Model Router",
			Detected:      cursorDet,
			DetectReason:  cursorWhy,
			Synced:        agentsSynced && mcpSynced,
			BootstrapFile: "AGENTS.md + .mcp.json",
			ConfigFormat:  "JSON (.cursor/mcp.json)",
			ConfigSnippet: mcpJSON,
			BootCommand:   bootCmd,
		},
	}

	return SyncReport{
		TargetDir:        absTarget,
		WorkDir:          absWork,
		CompiledMarkdown: CompileBootstrapBlock(absWork, directives, projects),
		UpdatedFiles:     []string{},
		Adapters:         adapters,
	}
}

// SyncWorkspace non-destructively injects or updates the fenced <!-- AXOLOOM:BEGIN --> block
// inside AGENTS.md, CLAUDE.md, and GEMINI.md in targetDir, plus merges axoloom into .mcp.json.
func SyncWorkspace(workDir, targetDir string, directives []store.Directive, projects []store.ProjectSummary) (SyncReport, error) {
	absWork, err := filepath.Abs(workDir)
	if err != nil {
		return SyncReport{}, err
	}
	if strings.TrimSpace(targetDir) == "" {
		targetDir = absWork
	}
	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return SyncReport{}, err
	}
	if err := os.MkdirAll(absTarget, 0o755); err != nil {
		return SyncReport{}, err
	}

	block := CompileBootstrapBlock(absWork, directives, projects)
	var updated []string
	seenResolved := map[string]bool{}

	for _, mdName := range []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md"} {
		full := filepath.Join(absTarget, mdName)
		resolved := full
		if evalPath, err := filepath.EvalSymlinks(full); err == nil {
			resolved = evalPath
		}
		if seenResolved[resolved] {
			updated = append(updated, full)
			continue
		}
		if err := upsertFencedBlock(full, block); err != nil {
			return SyncReport{}, err
		}
		seenResolved[resolved] = true
		updated = append(updated, full)
	}

	mcpPath := filepath.Join(absTarget, ".mcp.json")
	if err := upsertMCPJSON(mcpPath, absWork); err != nil {
		return SyncReport{}, err
	}
	updated = append(updated, mcpPath)

	rep := InspectHarnesses(absWork, absTarget, directives, projects)
	rep.UpdatedFiles = updated
	return rep, nil
}

func upsertFencedBlock(filePath, block string) error {
	existingBytes, err := os.ReadFile(filePath)
	var next string
	if err != nil {
		next = block + "\n"
	} else {
		existing := string(existingBytes)
		startIdx := strings.Index(existing, BeginMarker)
		endIdx := strings.Index(existing, EndMarker)
		if startIdx >= 0 && endIdx > startIdx {
			next = existing[:startIdx] + block + existing[endIdx+len(EndMarker):]
		} else {
			trimmed := strings.TrimRight(existing, "\n")
			if trimmed == "" {
				next = block + "\n"
			} else {
				next = trimmed + "\n\n" + block + "\n"
			}
		}
	}
	return os.WriteFile(filePath, []byte(next), 0o644)
}

func upsertMCPJSON(mcpPath, absWork string) error {
	root := map[string]any{}
	if raw, err := os.ReadFile(mcpPath); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &root)
	}
	servers, ok := root["mcpServers"].(map[string]any)
	if !ok || servers == nil {
		servers = map[string]any{}
	}
	servers["axoloom"] = map[string]any{
		"command": resolveAxoloomBin(),
		"args":    []string{"mcp", "--dir", absWork},
	}
	root["mcpServers"] = servers
	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(mcpPath, append(encoded, '\n'), 0o644)
}

// SyncGlobalHarnesses safely backs up and registers the axoloom stdio MCP server across
// detected user-level AI desktop and CLI client configurations (Claude Desktop, Claude Code,
// Cursor, Antigravity, Gemini CLI, OpenAI Codex CLI, and OpenCode).
func SyncGlobalHarnesses(workDir string) ([]string, error) {
	absWork, err := filepath.Abs(workDir)
	if err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil, fmt.Errorf("unable to resolve user home directory")
	}
	bin := resolveAxoloomBin()
	var updated []string

	backupOnce := func(p string) {
		if raw, rerr := os.ReadFile(p); rerr == nil && len(raw) > 0 {
			bak := p + ".bak.axoloom"
			if _, serr := os.Stat(bak); os.IsNotExist(serr) {
				_ = os.WriteFile(bak, raw, 0o600)
			}
		}
	}

	// 1. Standard JSON mcpServers clients (create/update when parent directory or file exists)
	jsonTargets := []string{
		filepath.Join(home, ".claude.json"),
		filepath.Join(home, "Library", "Application Support", "Claude", "claude_desktop_config.json"),
		filepath.Join(home, ".config", "Claude", "claude_desktop_config.json"),
		filepath.Join(home, ".cursor", "mcp.json"),
		filepath.Join(home, ".gemini", "config", "mcp_config.json"),
		filepath.Join(home, ".gemini", "antigravity", "mcp_config.json"),
	}
	if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
		jsonTargets = append(jsonTargets, filepath.Join(appData, "Claude", "claude_desktop_config.json"))
	}
	for _, target := range jsonTargets {
		parent := filepath.Dir(target)
		if target != filepath.Join(home, ".claude.json") {
			if _, perr := os.Stat(parent); os.IsNotExist(perr) {
				continue
			}
		} else {
			// Only write ~/.claude.json if ~/.claude or ~/.claude.json or claude binary exists
			_, fErr := os.Stat(target)
			_, dErr := os.Stat(filepath.Join(home, ".claude"))
			_, bErr := exec.LookPath("claude")
			if os.IsNotExist(fErr) && os.IsNotExist(dErr) && bErr != nil {
				continue
			}
		}
		backupOnce(target)
		if uerr := upsertMCPJSON(target, absWork); uerr == nil {
			updated = append(updated, target)
		}
	}

	// 2. OpenAI Codex CLI (~/.codex/config.toml)
	codexDir := filepath.Join(home, ".codex")
	if _, serr := os.Stat(codexDir); serr == nil {
		codexCfg := filepath.Join(codexDir, "config.toml")
		raw, _ := os.ReadFile(codexCfg)
		text := string(raw)
		if !strings.Contains(text, "[mcp_servers.axoloom]") {
			backupOnce(codexCfg)
			snippet := fmt.Sprintf("\n[mcp_servers.axoloom]\ncommand = %q\nargs = [\"mcp\", \"--dir\", %q]\n", bin, absWork)
			if werr := os.WriteFile(codexCfg, []byte(strings.TrimRight(text, "\n")+snippet), 0o600); werr == nil {
				updated = append(updated, codexCfg)
			}
		}
	}

	// 3. OpenCode (~/.config/opencode/opencode.json)
	ocDir := filepath.Join(home, ".config", "opencode")
	if _, serr := os.Stat(ocDir); serr == nil {
		ocCfg := filepath.Join(ocDir, "opencode.json")
		backupOnce(ocCfg)
		root := map[string]any{}
		if raw, rerr := os.ReadFile(ocCfg); rerr == nil && len(raw) > 0 {
			_ = json.Unmarshal(raw, &root)
		}
		mcpMap, ok := root["mcp"].(map[string]any)
		if !ok || mcpMap == nil {
			mcpMap = map[string]any{}
		}
		if serversSub, hasServers := mcpMap["servers"].(map[string]any); hasServers && serversSub != nil {
			serversSub["axoloom"] = map[string]any{
				"type":    "local",
				"command": []string{bin, "mcp", "--dir", absWork},
			}
			mcpMap["servers"] = serversSub
		} else {
			mcpMap["axoloom"] = map[string]any{
				"type":    "local",
				"command": []string{bin, "mcp", "--dir", absWork},
				"enabled": true,
			}
		}
		root["mcp"] = mcpMap
		if enc, merr := json.MarshalIndent(root, "", "  "); merr == nil {
			if werr := os.WriteFile(ocCfg, append(enc, '\n'), 0o644); werr == nil {
				updated = append(updated, ocCfg)
			}
		}
	}

	return updated, nil
}
