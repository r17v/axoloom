package handoff_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/r17v/axoloom/internal/handoff"
)

func TestWriteCheckpointKeepsFiveActiveAndArchivesAll(t *testing.T) {
	ws := t.TempDir()
	var target string
	var err error
	for i := 1; i <= 7; i++ {
		target, err = handoff.WriteCheckpoint(ws, "workstation", fmt.Sprintf("Milestone %d completed.", i))
		if err != nil {
			t.Fatal(err)
		}
	}

	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	activeCount := strings.Count(string(raw), "\n## ")
	if activeCount != 5 {
		t.Fatalf("expected 5 active entries in channel file, got %d:\n%s", activeCount, string(raw))
	}

	archivePath := filepath.Join(ws, ".axoloom", "handoff", "archive", time.Now().UTC().Format("2006-01")+".md")
	archRaw, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("expected monthly archive file at %s: %v", archivePath, err)
	}
	for i := 1; i <= 7; i++ {
		want := fmt.Sprintf("Milestone %d completed.", i)
		if !strings.Contains(string(archRaw), want) {
			t.Fatalf("archive missing %q", want)
		}
	}

	// Verify UTF-8 safe truncation on long multi-byte summary
	unicodeSummary := strings.Repeat("こんにちは世界🚀", 80)
	if _, err := handoff.WriteCheckpoint(ws, "utf8-dev", unicodeSummary); err != nil {
		t.Fatal(err)
	}
	latest := handoff.ReadLatestCheckpoints(ws, "")
	for _, ch := range latest {
		if !utf8.ValidString(ch.Latest) {
			t.Fatalf("invalid UTF-8 in truncated checkpoint for %s", ch.Channel)
		}
	}
}
