package harness_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r17v/axoloom/internal/harness"
	"github.com/r17v/axoloom/internal/store"
)

func TestSyncWorkspacePreservesExistingUserRules(t *testing.T) {
	tmp := t.TempDir()
	agentsPath := filepath.Join(tmp, "AGENTS.md")
	original := "# Team Custom Header\n\nNever drop production tables.\n"
	if err := os.WriteFile(agentsPath, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}

	dirs := []store.Directive{
		{Scope: "global", Category: "workflow", Title: "Boot First", Body: "Always call axoloom_session_boot."},
	}
	projects := []store.ProjectSummary{
		{Name: "billing-service", Notes: 4, CodeNodes: 32, Guardrails: 2},
	}

	rep, err := harness.SyncWorkspace(tmp, tmp, dirs, projects)
	if err != nil {
		t.Fatalf("SyncWorkspace error: %v", err)
	}
	if len(rep.UpdatedFiles) < 4 {
		t.Fatalf("expected 4 updated files, got %v", rep.UpdatedFiles)
	}

	afterBytes, err := os.ReadFile(agentsPath)
	if err != nil {
		t.Fatal(err)
	}
	after := string(afterBytes)
	if !strings.Contains(after, "# Team Custom Header") || !strings.Contains(after, "Never drop production tables.") {
		t.Fatalf("custom user content was lost: %s", after)
	}
	if !strings.Contains(after, harness.BeginMarker) || !strings.Contains(after, "Boot First") {
		t.Fatalf("axoloom fenced block missing: %s", after)
	}

	// Second idempotent sync updates block in-place without duplicating
	dirs[0].Body = "Updated rule text."
	if _, err := harness.SyncWorkspace(tmp, tmp, dirs, projects); err != nil {
		t.Fatal(err)
	}
	secondBytes, _ := os.ReadFile(agentsPath)
	second := string(secondBytes)
	if strings.Count(second, harness.BeginMarker) != 1 {
		t.Fatalf("expected exactly 1 begin marker after re-sync, got %d", strings.Count(second, harness.BeginMarker))
	}
	if !strings.Contains(second, "Updated rule text.") {
		t.Fatalf("expected updated directive in block: %s", second)
	}
}
