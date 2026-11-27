package guard_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/r17v/axoloom/internal/guard"
)

// TestRepositoryZeroLeakage ensures this open-source repository remains 100% pure engine code
// with zero leaked secrets, zero workstation-specific paths, zero AI-slop cliches, and zero
// matches against the developer's external private denylist (~/.config/axoloom/private-denylist.txt).
func TestRepositoryZeroLeakage(t *testing.T) {
	repoRoot := filepath.Join("..", "..")
	rep, err := guard.AuditPath(repoRoot, nil)
	if err != nil {
		t.Fatalf("AuditPath failed: %v", err)
	}
	if rep.ScannedFiles == 0 {
		t.Fatalf("expected scanned files > 0")
	}
	if !rep.OK {
		for _, f := range rep.Findings {
			t.Errorf("[%s] %s at %s:%d — %s", f.Severity, f.Rule, f.Path, f.Line, f.Message)
		}
	}
}

func TestGuardDetectsViolations(t *testing.T) {
	tmp := t.TempDir()
	badCSS := ".btn { outline: none; color: #fff; }\n"
	if err := os.WriteFile(filepath.Join(tmp, "bad.css"), []byte(badCSS), 0o644); err != nil {
		t.Fatal(err)
	}
	badMD := "# Pitch\nThis tool is a total game-changer for teams.\n"
	if err := os.WriteFile(filepath.Join(tmp, "pitch.md"), []byte(badMD), 0o644); err != nil {
		t.Fatal(err)
	}
	customDoc := "Internal project codename: forbidden_alpha_client\n"
	if err := os.WriteFile(filepath.Join(tmp, "notes.txt.md"), []byte(customDoc), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := guard.AuditPath(tmp, []string{"forbidden_alpha_client"})
	if err != nil {
		t.Fatalf("AuditPath error: %v", err)
	}
	if rep.OK || len(rep.Findings) < 3 {
		t.Fatalf("expected at least 3 findings, got %+v", rep.Findings)
	}
}
