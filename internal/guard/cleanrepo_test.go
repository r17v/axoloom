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

func TestGuardSecretRulesAndSymlinkSafety(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "proj")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	// Construct synthetic tokens via concatenation so the repository scanner itself stays clean.
	samples := "k1=" + "sk_live_" + "1234567890abcdefghij\n" +
		"k2=" + "xoxb-" + "1234567890abcdefghij1234\n" +
		"k3=" + "postgres://admin:" + "supersecretpass@db.example/app\n" +
		"k4=" + "eyJhbGciOiJIUzI1NiJ9." + "eyJzdWIiOiIxMjM0NTY3ODkwIn0." + "abcdefghijklmnopqrstuv\n"
	if err := os.WriteFile(filepath.Join(repo, "cfg.txt.sh"), []byte(samples), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(tmp, "outside.sh")
	_ = os.WriteFile(outside, []byte("k="+"sk_live_"+"zzzzzzzzzzzzzzzzzzzz\n"), 0o644)
	_ = os.Symlink(outside, filepath.Join(repo, "link.sh"))

	// Audit via symlinked root directory must still scan files and ignore internal symlink.
	repoLink := filepath.Join(tmp, "proj-link")
	_ = os.Symlink(repo, repoLink)

	rep, err := guard.AuditPath(repoLink, nil)
	if err != nil {
		t.Fatalf("AuditPath symlink root error: %v", err)
	}
	if rep.ScannedFiles != 1 {
		t.Fatalf("expected exactly 1 scanned file (skipping internal symlink), got %d", rep.ScannedFiles)
	}
	if len(rep.Findings) < 4 {
		t.Fatalf("expected >=4 secret findings, got %+v", rep.Findings)
	}
}
