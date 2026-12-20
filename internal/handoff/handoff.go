package handoff

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var safeDeviceRe = regexp.MustCompile(`[^a-z0-9_-]+`)

func WriteCheckpoint(workDir, device, summary string) (string, error) {
	cleanDev := safeDeviceRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(device)), "-")
	cleanDev = strings.Trim(cleanDev, "-")
	if cleanDev == "" {
		cleanDev = "default"
	}
	summary = strings.TrimSpace(summary)
	if summary == "" {
		return "", fmt.Errorf("summary must not be empty")
	}

	handoffDir := filepath.Join(workDir, ".axoloom", "handoff")
	if err := os.MkdirAll(handoffDir, 0o755); err != nil {
		return "", err
	}

	target := filepath.Join(handoffDir, cleanDev+".md")
	ts := time.Now().UTC().Format("2006-01-02 15:04 UTC")
	entry := fmt.Sprintf("## %s (%s)\n\n%s\n", ts, cleanDev, summary)

	var older []string
	if raw, err := os.ReadFile(target); err == nil {
		parts := strings.Split(string(raw), "\n## ")
		for idx, p := range parts {
			p = strings.TrimSpace(p)
			if p == "" || strings.HasPrefix(p, "# Axoloom Channel:") {
				continue
			}
			if idx > 0 || strings.HasPrefix(string(raw), "## ") {
				if !strings.HasPrefix(p, "## ") {
					p = "## " + p
				}
				older = append(older, p)
			}
			if len(older) >= 4 {
				break
			}
		}
	}

	header := fmt.Sprintf("# Axoloom Channel: %s\n\n", cleanDev)
	all := append([]string{strings.TrimSpace(entry)}, older...)
	finalContent := header + strings.Join(all, "\n\n") + "\n"

	tmp := fmt.Sprintf("%s.tmp.%d", target, os.Getpid())
	if err := os.WriteFile(tmp, []byte(finalContent), 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, target); err != nil {
		return "", err
	}

	// Lossless monthly archive so checkpoints rotated past 5 entries are never permanently lost.
	archiveDir := filepath.Join(handoffDir, "archive")
	if err := os.MkdirAll(archiveDir, 0o755); err == nil {
		monthFile := filepath.Join(archiveDir, time.Now().UTC().Format("2006-01")+".md")
		if f, oerr := os.OpenFile(monthFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); oerr == nil {
			_, _ = f.WriteString(strings.TrimSpace(entry) + "\n\n")
			_ = f.Close()
		}
	}
	return target, nil
}

type ChannelEntry struct {
	Channel string `json:"channel"`
	Latest  string `json:"latest"`
	Path    string `json:"path"`
}

func ReadLatestCheckpoints(workDir, vaultDir string) []ChannelEntry {
	out := []ChannelEntry{}
	seen := map[string]bool{}

	collectFile := func(channel, path string) {
		if seen[channel] {
			return
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return
		}
		text := strings.TrimSpace(string(raw))
		if text == "" {
			return
		}
		snippet := extractFirstSection(text)
		if snippet == "" {
			return
		}
		seen[channel] = true
		out = append(out, ChannelEntry{
			Channel: channel,
			Latest:  snippet,
			Path:    path,
		})
	}

	hDir := filepath.Join(workDir, ".axoloom", "handoff")
	if entries, err := os.ReadDir(hDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
				ch := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
				collectFile(ch, filepath.Join(hDir, e.Name()))
			}
		}
	}

	if strings.TrimSpace(vaultDir) != "" {
		_ = filepath.WalkDir(vaultDir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				name := d.Name()
				lowerDir := strings.ToLower(name)
				if strings.HasPrefix(name, ".") || strings.Contains(lowerDir, "archive") || strings.Contains(lowerDir, "arsip") || name == "node_modules" {
					if path != vaultDir {
						return filepath.SkipDir
					}
				}
				return nil
			}
			lower := strings.ToLower(d.Name())
			if strings.HasSuffix(lower, ".md") && strings.HasPrefix(lower, "handoff ") {
				ch := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
				collectFile(ch, path)
			}
			return nil
		})
	}
	return out
}

func truncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "..."
}

func extractFirstSection(md string) string {
	body := md
	if strings.HasPrefix(body, "---\n") {
		if end := strings.Index(body[4:], "\n---\n"); end >= 0 {
			body = body[4+end+5:]
		}
	}
	idx := strings.Index(body, "## ")
	if idx >= 0 {
		sub := body[idx:]
		if next := strings.Index(sub[3:], "\n## "); next >= 0 {
			sub = sub[:3+next]
		}
		if len(sub) > 520 {
			sub = truncateUTF8(sub, 520)
		}
		return strings.TrimSpace(sub)
	}
	if len(body) > 420 {
		body = truncateUTF8(body, 420)
	}
	return strings.TrimSpace(body)
}
