package gitops

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type FileStatus struct {
	Status  string `json:"status"`
	RelPath string `json:"rel_path"`
}

type RepoState struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Kind    string       `json:"kind"`
	Root    string       `json:"root"`
	Branch  string       `json:"branch"`
	Ahead   int          `json:"ahead"`
	Behind  int          `json:"behind"`
	Clean   bool         `json:"clean"`
	Changes []FileStatus `json:"changes"`
}

func InspectAll(vaultRoot string, repos []string) []RepoState {
	var out []RepoState
	seen := map[string]bool{}

	addRepo := func(id, kind, dir string) {
		if strings.TrimSpace(dir) == "" {
			return
		}
		abs, err := filepath.Abs(dir)
		if err != nil || seen[abs] {
			return
		}
		if _, statErr := os.Stat(filepath.Join(abs, ".git")); statErr != nil {
			return
		}
		seen[abs] = true
		out = append(out, inspectSingle(id, kind, abs))
	}

	addRepo("vault", "vault", vaultRoot)
	for _, r := range repos {
		abs, err := filepath.Abs(r)
		if err == nil {
			addRepo("repo:"+filepath.Base(abs), "code", abs)
		}
	}
	return out
}

func inspectSingle(id, kind, absRoot string) RepoState {
	st := RepoState{
		ID:      id,
		Name:    filepath.Base(absRoot),
		Kind:    kind,
		Root:    absRoot,
		Branch:  "HEAD",
		Changes: []FileStatus{},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if bOut, err := exec.CommandContext(ctx, "git", "-C", absRoot, "rev-parse", "--abbrev-ref", "HEAD").Output(); err == nil {
		st.Branch = strings.TrimSpace(string(bOut))
	}

	if abOut, err := exec.CommandContext(ctx, "git", "-C", absRoot, "rev-list", "--left-right", "--count", "HEAD...@{upstream}").Output(); err == nil {
		fields := strings.Fields(string(abOut))
		if len(fields) == 2 {
			st.Ahead, _ = strconv.Atoi(fields[0])
			st.Behind, _ = strconv.Atoi(fields[1])
		}
	}

	if sOut, err := exec.CommandContext(ctx, "git", "-C", absRoot, "status", "--porcelain=v1", "-uall").Output(); err == nil {
		for _, line := range strings.Split(string(sOut), "\n") {
			if len(line) < 4 {
				continue
			}
			code := strings.TrimSpace(line[:2])
			if code == "" {
				code = "M"
			}
			rel := strings.Trim(strings.TrimSpace(line[3:]), `"`)
			if idx := strings.Index(rel, " -> "); idx >= 0 {
				rel = strings.TrimSpace(rel[idx+4:])
			}
			if rel == "" || strings.HasPrefix(rel, ".obsidian/") || strings.HasPrefix(rel, ".axoloom/") {
				continue
			}
			st.Changes = append(st.Changes, FileStatus{
				Status:  code,
				RelPath: rel,
			})
			if len(st.Changes) >= 60 {
				break
			}
		}
	}

	st.Clean = len(st.Changes) == 0
	return st
}

func ReadDiff(repoRoot, relPath string) (string, error) {
	absRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		return "", err
	}
	cleanRel := filepath.Clean(strings.TrimPrefix(filepath.FromSlash(strings.TrimSpace(relPath)), string(filepath.Separator)))
	if cleanRel == "." || cleanRel == "" || strings.HasPrefix(cleanRel, "..") {
		return "", fmt.Errorf("invalid relative path")
	}
	full := filepath.Join(absRoot, cleanRel)
	relCheck, rerr := filepath.Rel(absRoot, full)
	if rerr != nil || strings.HasPrefix(relCheck, "..") {
		return "", fmt.Errorf("path escapes repository")
	}
	realRoot, rerr := filepath.EvalSymlinks(absRoot)
	if rerr != nil {
		return "", fmt.Errorf("resolve repository root: %w", rerr)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()

	out, _ := exec.CommandContext(ctx, "git", "-C", absRoot, "diff", "HEAD", "--", filepath.ToSlash(cleanRel)).Output()
	diffText := string(out)
	if strings.TrimSpace(diffText) == "" {
		// Untracked file preview (refuse symlinks or paths escaping repository root)
		linfo, lerr := os.Lstat(full)
		if lerr == nil {
			if linfo.Mode()&os.ModeSymlink != 0 {
				return "", fmt.Errorf("refusing to preview symlink outside repository")
			}
			realFull, ferr := filepath.EvalSymlinks(full)
			if ferr != nil {
				return "", fmt.Errorf("resolve file path: %w", ferr)
			}
			relReal, relErr := filepath.Rel(realRoot, realFull)
			if relErr != nil || relReal == ".." || strings.HasPrefix(relReal, ".."+string(filepath.Separator)) {
				return "", fmt.Errorf("path escapes repository")
			}
			if linfo.Size() > 2*1024*1024 {
				diffText = "(File too large for inline diff preview)"
			} else if raw, rerr := os.ReadFile(realFull); rerr == nil {
				diffText = fmt.Sprintf("--- /dev/null\n+++ b/%s\n%s", filepath.ToSlash(cleanRel), string(raw))
			} else {
				diffText = "(No textual diff available)"
			}
		} else {
			diffText = "(No textual diff available)"
		}
	}
	const maxDiffBytes = 32 * 1024
	if len(diffText) > maxDiffBytes {
		cut := maxDiffBytes
		for cut > 0 && !utf8.RuneStart(diffText[cut]) {
			cut--
		}
		diffText = diffText[:cut] + "\n... [diff truncated at 32 KB]"
	}
	return diffText, nil
}

// CommitVaultDocs stages only knowledge files (.md, .canvas, .base) inside vaultRoot and creates an atomic commit.
func CommitVaultDocs(vaultRoot, message string) (string, error) {
	msg := strings.TrimSpace(message)
	if msg == "" {
		return "", fmt.Errorf("commit message is required")
	}
	absVault, err := filepath.Abs(vaultRoot)
	if err != nil {
		return "", err
	}
	st := inspectSingle("vault", "vault", absVault)
	var stagePaths []string
	for _, ch := range st.Changes {
		lower := strings.ToLower(ch.RelPath)
		if strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".canvas") || strings.HasSuffix(lower, ".base") {
			stagePaths = append(stagePaths, ch.RelPath)
		}
	}
	if len(stagePaths) == 0 {
		return "", fmt.Errorf("no modified .md, .canvas, or .base files to commit in vault")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	addArgs := append([]string{"-C", absVault, "add", "--"}, stagePaths...)
	if out, err := exec.CommandContext(ctx, "git", addArgs...).CombinedOutput(); err != nil {
		return "", fmt.Errorf("git add failed: %s", strings.TrimSpace(string(out)))
	}
	out, err := exec.CommandContext(ctx, "git", "-C", absVault, "commit", "-m", msg).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git commit failed: %s", strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// PullFastForward executes a safe non-destructive fast-forward pull on a repository.
func PullFastForward(repoRoot string) (string, error) {
	absRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "git", "-C", absRoot, "pull", "--ff-only").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("fast-forward pull blocked: %s", strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}
