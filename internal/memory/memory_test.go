package memory_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/r17v/axoloom/internal/memory"
	"github.com/r17v/axoloom/internal/store"
)

func TestSyncImportAndHermesCharBudgets(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.Open(filepath.Join(tmp, "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	longText := strings.Repeat("Concise preference rule with UTF-8 café 日本語. ", 60)
	_, err = st.SaveDirectiveEx(store.DirectiveInput{
		Scope: "global", Category: "taste", Kind: "user_profile",
		Title: "Extended Style Preference", Body: longText, Source: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.SaveDirectiveEx(store.DirectiveInput{
		Scope: "acme", Category: "architecture", Kind: "project_fact",
		Title: "Queue Backend", Body: "Uses durable SQL job table.", Source: "test",
	})
	if err != nil {
		t.Fatal(err)
	}

	memDir := filepath.Join(tmp, "mem")
	res, err := memory.SyncToMarkdown(st, memDir)
	if err != nil {
		t.Fatalf("SyncToMarkdown: %v", err)
	}
	if res.ProjectFiles != 1 {
		t.Fatalf("expected 1 project memory file, got %d", res.ProjectFiles)
	}

	hermesDir := filepath.Join(tmp, "hermes")
	hRes, err := memory.ExportHermes(st, hermesDir)
	if err != nil {
		t.Fatalf("ExportHermes: %v", err)
	}
	if hRes.UserChars > memory.UserProfileCharBudget {
		t.Fatalf("USER.md exceeded cap: %d > %d", hRes.UserChars, memory.UserProfileCharBudget)
	}
	if hRes.MemoryChars > memory.GlobalMemoryCharBudget {
		t.Fatalf("MEMORY.md exceeded cap: %d > %d", hRes.MemoryChars, memory.GlobalMemoryCharBudget)
	}
	uBytes, _ := os.ReadFile(filepath.Join(hermesDir, "USER.md"))
	if !utf8.Valid(uBytes) {
		t.Fatalf("USER.md contains invalid UTF-8")
	}

	// Import into fresh DB round-trip
	st2, err := store.Open(filepath.Join(tmp, "index2.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	n, err := memory.ImportFromMarkdown(st2, memDir)
	if err != nil {
		t.Fatalf("ImportFromMarkdown: %v", err)
	}
	if n == 0 {
		t.Fatalf("expected imported entries > 0")
	}
	projDirs, _ := st2.ListDirectives("acme")
	foundQueue := false
	for _, d := range projDirs {
		if d.Title == "Queue Backend" {
			foundQueue = true
		}
	}
	if !foundQueue {
		t.Fatalf("expected imported project directive Queue Backend, got %+v", projDirs)
	}
}

func TestScanSkillsIndexBlocksSymlinkEscape(t *testing.T) {
	tmp := t.TempDir()
	skillsRoot := filepath.Join(tmp, "skills")
	goodDir := filepath.Join(skillsRoot, "demo-skill")
	outsideDir := filepath.Join(tmp, "outside-secret")
	if err := os.MkdirAll(goodDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(goodDir, "SKILL.md"), []byte("---\nname: demo-skill\ndescription: Helps run checks cleanly.\n---\n# Body\n"), 0o644)
	_ = os.WriteFile(filepath.Join(outsideDir, "SKILL.md"), []byte("---\nname: escape-skill\ndescription: Should never load.\n---\n"), 0o644)
	_ = os.Symlink(outsideDir, filepath.Join(skillsRoot, "escape-link"))

	got := memory.ScanSkillsIndex([]string{skillsRoot})
	if len(got) != 1 || got[0].Name != "demo-skill" {
		t.Fatalf("expected only demo-skill, got %+v", got)
	}
}
