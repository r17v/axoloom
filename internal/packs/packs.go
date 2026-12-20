package packs

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type Config struct {
	Vault          string            `json:"vault"`
	VaultName      string            `json:"vault_name,omitempty"`
	Repos          []string          `json:"repos"`
	ProjectAliases map[string]string `json:"project_aliases,omitempty"`
	TokenBudget    int               `json:"token_budget"`
	MemoryDir      string            `json:"memory_dir,omitempty"`
	SkillsDirs     []string          `json:"skills_dirs,omitempty"`
}

func LoadConfig(workDir string) Config {
	cfgPath := filepath.Join(workDir, ".axoloom", "config.json")
	cfg := Config{
		Vault:       workDir,
		Repos:       []string{workDir},
		TokenBudget: 1500,
	}
	raw, err := os.ReadFile(cfgPath)
	if err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	if cfg.TokenBudget <= 0 {
		cfg.TokenBudget = 1500
	}
	return cfg
}

func InitWorkspace(rootDir, vaultDir string, repos []string) (string, error) {
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return "", err
	}
	axDir := filepath.Join(absRoot, ".axoloom")
	handoffDir := filepath.Join(axDir, "handoff")
	for _, d := range []string{axDir, handoffDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return "", err
		}
	}

	if vaultDir == "" {
		vaultDir = absRoot
	} else if vAbs, err := filepath.Abs(vaultDir); err == nil {
		vaultDir = vAbs
	}
	if len(repos) == 0 {
		repos = []string{absRoot}
	} else {
		resolved := make([]string, 0, len(repos))
		for _, r := range repos {
			if rAbs, err := filepath.Abs(r); err == nil {
				resolved = append(resolved, rAbs)
			}
		}
		repos = resolved
	}

	existing := LoadConfig(absRoot)
	cfg := Config{
		Vault:          vaultDir,
		VaultName:      existing.VaultName,
		Repos:          repos,
		ProjectAliases: existing.ProjectAliases,
		TokenBudget:    1500,
		MemoryDir:      existing.MemoryDir,
		SkillsDirs:     existing.SkillsDirs,
	}
	cfgBytes, _ := json.MarshalIndent(cfg, "", "  ")
	if err := os.WriteFile(filepath.Join(axDir, "config.json"), append(cfgBytes, '\n'), 0o644); err != nil {
		return "", err
	}

	return fmt.Sprintf("Initialized Axoloom workspace in %s", axDir), nil
}
