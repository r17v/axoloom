package gitops_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/r17v/axoloom/internal/gitops"
)

func TestReadDiffRejectsSymlinkEscape(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	outside := filepath.Join(tmp, "secret.txt")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, []byte("TOP_SECRET_VALUE"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(repo, "leak.txt")
	if err := os.Symlink(outside, linkPath); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}

	if _, err := gitops.ReadDiff(repo, "leak.txt"); err == nil {
		t.Fatalf("expected ReadDiff to refuse symlink escape")
	}
}
