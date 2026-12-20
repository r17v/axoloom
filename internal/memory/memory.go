package memory

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/r17v/axoloom/internal/store"
)

const (
	UserProfileCharBudget   = 1375
	GlobalMemoryCharBudget  = 2200
	ProjectMemoryCharBudget = 2000
	MaxSkillsIndex          = 60
)

type SyncResult struct {
	Dir           string   `json:"dir"`
	FilesWritten  []string `json:"files_written"`
	UserChars     int      `json:"user_chars"`
	MemoryChars   int      `json:"memory_chars"`
	ProjectFiles  int      `json:"project_files"`
	TruncatedDocs []string `json:"truncated_docs,omitempty"`
}

type SkillSummary struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Path        string `json:"path"`
}

var (
	safeScopeRe = regexp.MustCompile(`[^a-z0-9._-]+`)
	mdEntryRe   = regexp.MustCompile(`^-\s+\[([^\]]+)\]\s+\*\*([^*]+)\*\*:\s*(.+)$`)
)

func sanitizeScopeFile(scope string) string {
	s := safeScopeRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(scope)), "-")
	s = strings.Trim(s, "-.")
	if s == "" {
		return "default"
	}
	return s
}

func truncateRunes(s string, maxChars int) (string, bool) {
	if maxChars <= 0 {
		return "", len(s) > 0
	}
	if utf8.RuneCountInString(s) <= maxChars {
		return s, false
	}
	r := []rune(s)
	if maxChars <= 3 {
		return string(r[:maxChars]), true
	}
	return string(r[:maxChars-3]) + "...", true
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp.%d", path, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func renderMemoryFile(title, scope, kind string, items []store.Directive, charBudget int, includeFrontmatter bool) (string, int, bool) {
	var bodyBuf strings.Builder
	if includeFrontmatter {
		fmt.Fprintf(&bodyBuf, "---\ntitle: %s\nscope: %s\nkind: %s\nupdated: %s\n---\n\n", title, scope, kind, time.Now().UTC().Format("2006-01-02"))
	}
	fmt.Fprintf(&bodyBuf, "# %s\n\n", title)

	truncated := false
	for _, d := range items {
		cleanBody := strings.TrimSpace(strings.ReplaceAll(d.Body, "\n", " "))
		cleanTitle := strings.TrimSpace(strings.ReplaceAll(d.Title, "\n", " "))
		line := fmt.Sprintf("- [%s] **%s**: %s\n", d.Category, cleanTitle, cleanBody)
		if charBudget > 0 && utf8.RuneCountInString(bodyBuf.String())+utf8.RuneCountInString(line) > charBudget {
			remaining := charBudget - utf8.RuneCountInString(bodyBuf.String()) - 1
			if remaining >= 32 {
				cut, _ := truncateRunes(strings.TrimSuffix(line, "\n"), remaining)
				bodyBuf.WriteString(cut + "\n")
			}
			truncated = true
			break
		}
		bodyBuf.WriteString(line)
	}
	out := bodyBuf.String()
	return out, utf8.RuneCountInString(out), truncated
}

func partitionDirectives(all []store.Directive) (userItems, globalItems []store.Directive, byProject map[string][]store.Directive) {
	byProject = map[string][]store.Directive{}
	for _, d := range all {
		if d.Status != "" && d.Status != "active" {
			continue
		}
		scopeLow := strings.ToLower(strings.TrimSpace(d.Scope))
		if scopeLow == "" || scopeLow == "global" {
			if d.Kind == "user_profile" || d.Category == "soul" || d.Category == "taste" {
				userItems = append(userItems, d)
			} else {
				globalItems = append(globalItems, d)
			}
			continue
		}
		byProject[d.Scope] = append(byProject[d.Scope], d)
	}
	return userItems, globalItems, byProject
}

// SyncToMarkdown writes human-auditable, Git-syncable USER.md, MEMORY.md, and projects/<scope>.md files.
func SyncToMarkdown(st *store.Store, outDir string) (SyncResult, error) {
	if strings.TrimSpace(outDir) == "" {
		return SyncResult{}, fmt.Errorf("memory output directory is required")
	}
	all, err := st.ListDirectivesByStatus("", "active")
	if err != nil {
		return SyncResult{}, err
	}
	userItems, globalItems, byProject := partitionDirectives(all)
	res := SyncResult{Dir: outDir, FilesWritten: []string{}}

	userMD, uChars, uTrunc := renderMemoryFile("User Profile", "global", "user_profile", userItems, UserProfileCharBudget, true)
	userPath := filepath.Join(outDir, "USER.md")
	if err := writeAtomic(userPath, []byte(userMD)); err != nil {
		return res, err
	}
	res.FilesWritten = append(res.FilesWritten, userPath)
	res.UserChars = uChars
	if uTrunc {
		res.TruncatedDocs = append(res.TruncatedDocs, "USER.md")
	}

	memMD, mChars, mTrunc := renderMemoryFile("Global Memory & Guardrails", "global", "memory", globalItems, GlobalMemoryCharBudget, true)
	memPath := filepath.Join(outDir, "MEMORY.md")
	if err := writeAtomic(memPath, []byte(memMD)); err != nil {
		return res, err
	}
	res.FilesWritten = append(res.FilesWritten, memPath)
	res.MemoryChars = mChars
	if mTrunc {
		res.TruncatedDocs = append(res.TruncatedDocs, "MEMORY.md")
	}

	projScopes := make([]string, 0, len(byProject))
	for sc := range byProject {
		projScopes = append(projScopes, sc)
	}
	sort.Strings(projScopes)
	for _, sc := range projScopes {
		fileName := sanitizeScopeFile(sc) + ".md"
		pMD, _, pTrunc := renderMemoryFile("Project Memory: "+sc, sc, "project_fact", byProject[sc], ProjectMemoryCharBudget, true)
		pPath := filepath.Join(outDir, "projects", fileName)
		if err := writeAtomic(pPath, []byte(pMD)); err != nil {
			return res, err
		}
		res.FilesWritten = append(res.FilesWritten, pPath)
		res.ProjectFiles++
		if pTrunc {
			res.TruncatedDocs = append(res.TruncatedDocs, "projects/"+fileName)
		}
	}
	return res, nil
}

// ExportHermes exports compact USER.md (<=1375 chars) and MEMORY.md (<=2200 chars) compatible with Hermes Agent.
func ExportHermes(st *store.Store, outDir string) (SyncResult, error) {
	if strings.TrimSpace(outDir) == "" {
		return SyncResult{}, fmt.Errorf("hermes export directory is required")
	}
	all, err := st.ListDirectivesByStatus("", "active")
	if err != nil {
		return SyncResult{}, err
	}
	userItems, globalItems, _ := partitionDirectives(all)
	res := SyncResult{Dir: outDir, FilesWritten: []string{}}

	userMD, uChars, uTrunc := renderMemoryFile("USER", "global", "user_profile", userItems, UserProfileCharBudget, false)
	if utf8.RuneCountInString(userMD) > UserProfileCharBudget {
		userMD, _ = truncateRunes(userMD, UserProfileCharBudget)
		uChars = utf8.RuneCountInString(userMD)
		uTrunc = true
	}
	userPath := filepath.Join(outDir, "USER.md")
	if err := writeAtomic(userPath, []byte(userMD)); err != nil {
		return res, err
	}
	res.FilesWritten = append(res.FilesWritten, userPath)
	res.UserChars = uChars
	if uTrunc {
		res.TruncatedDocs = append(res.TruncatedDocs, "USER.md")
	}

	memMD, mChars, mTrunc := renderMemoryFile("MEMORY", "global", "memory", globalItems, GlobalMemoryCharBudget, false)
	if utf8.RuneCountInString(memMD) > GlobalMemoryCharBudget {
		memMD, _ = truncateRunes(memMD, GlobalMemoryCharBudget)
		mChars = utf8.RuneCountInString(memMD)
		mTrunc = true
	}
	memPath := filepath.Join(outDir, "MEMORY.md")
	if err := writeAtomic(memPath, []byte(memMD)); err != nil {
		return res, err
	}
	res.FilesWritten = append(res.FilesWritten, memPath)
	res.MemoryChars = mChars
	if mTrunc {
		res.TruncatedDocs = append(res.TruncatedDocs, "MEMORY.md")
	}
	return res, nil
}

func parseMemoryMarkdown(raw, defaultScope, defaultKind string) (string, string, []store.DirectiveInput) {
	body := strings.ReplaceAll(raw, "\r\n", "\n")
	scope := defaultScope
	kind := defaultKind
	if strings.HasPrefix(body, "---\n") {
		if end := strings.Index(body[4:], "\n---\n"); end >= 0 {
			fm := body[4 : 4+end]
			body = body[4+end+5:]
			for _, line := range strings.Split(fm, "\n") {
				kv := strings.SplitN(line, ":", 2)
				if len(kv) != 2 {
					continue
				}
				k := strings.ToLower(strings.TrimSpace(kv[0]))
				v := strings.Trim(strings.TrimSpace(kv[1]), `"'`)
				if k == "scope" && v != "" {
					scope = v
				} else if k == "kind" && v != "" {
					kind = v
				}
			}
		}
	}
	var out []store.DirectiveInput
	for _, line := range strings.Split(body, "\n") {
		m := mdEntryRe.FindStringSubmatch(strings.TrimSpace(line))
		if len(m) != 4 {
			continue
		}
		cat := strings.ToLower(strings.TrimSpace(m[1]))
		title := strings.TrimSpace(m[2])
		entryBody := strings.TrimSpace(m[3])
		if title == "" || entryBody == "" {
			continue
		}
		inKind := kind
		if inKind == "memory" {
			if cat == "security" {
				inKind = "guardrail"
			} else {
				inKind = "rule"
			}
		}
		out = append(out, store.DirectiveInput{
			Scope:    scope,
			Category: cat,
			Kind:     inKind,
			Status:   "active",
			Title:    title,
			Body:     entryBody,
			Source:   "markdown-import",
		})
	}
	return scope, kind, out
}

// ImportFromMarkdown imports USER.md, MEMORY.md, and projects/*.md idempotently into SQLite directives.
func ImportFromMarkdown(st *store.Store, inDir string) (int, error) {
	if strings.TrimSpace(inDir) == "" {
		return 0, fmt.Errorf("memory input directory is required")
	}
	imported := 0
	importFile := func(path, defaultScope, defaultKind string) error {
		linfo, err := os.Lstat(path)
		if err != nil || linfo.Mode()&os.ModeSymlink != 0 || linfo.IsDir() {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		_, _, entries := parseMemoryMarkdown(string(raw), defaultScope, defaultKind)
		for _, in := range entries {
			if _, serr := st.SaveDirectiveEx(in); serr == nil {
				imported++
			}
		}
		return nil
	}

	_ = importFile(filepath.Join(inDir, "USER.md"), "global", "user_profile")
	_ = importFile(filepath.Join(inDir, "MEMORY.md"), "global", "memory")

	projDir := filepath.Join(inDir, "projects")
	if entries, err := os.ReadDir(projDir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
				continue
			}
			defScope := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			_ = importFile(filepath.Join(projDir, e.Name()), defScope, "project_fact")
		}
	}
	return imported, nil
}

// ScanSkillsIndex builds a progressive-disclosure index (name + 1-line description) from SKILL.md folders.
func ScanSkillsIndex(dirs []string) []SkillSummary {
	seen := map[string]bool{}
	var out []SkillSummary

	for _, rawDir := range dirs {
		dir := strings.TrimSpace(rawDir)
		if dir == "" {
			continue
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			continue
		}
		realRoot, rerr := filepath.EvalSymlinks(absDir)
		if rerr != nil {
			continue
		}
		entries, err := os.ReadDir(realRoot)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if len(out) >= MaxSkillsIndex {
				break
			}
			if e.Type()&os.ModeSymlink != 0 || !e.IsDir() {
				continue
			}
			skillPath := filepath.Join(realRoot, e.Name(), "SKILL.md")
			linfo, lerr := os.Lstat(skillPath)
			if lerr != nil || linfo.Mode()&os.ModeSymlink != 0 || linfo.IsDir() {
				continue
			}
			realSkill, serr := filepath.EvalSymlinks(skillPath)
			if serr != nil {
				continue
			}
			rel, relErr := filepath.Rel(realRoot, realSkill)
			if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				continue
			}
			f, oerr := os.Open(realSkill)
			if oerr != nil {
				continue
			}
			buf := make([]byte, 2048)
			n, _ := f.Read(buf)
			_ = f.Close()
			if n <= 0 {
				continue
			}
			name, desc := parseSkillFrontmatter(string(buf[:n]), e.Name())
			if name == "" || seen[strings.ToLower(name)] {
				continue
			}
			seen[strings.ToLower(name)] = true
			desc, _ = truncateRunes(desc, 100)
			out = append(out, SkillSummary{
				Name:        name,
				Description: desc,
				Path:        filepath.ToSlash(rel),
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func parseSkillFrontmatter(head, fallbackName string) (string, string) {
	text := strings.ReplaceAll(head, "\r\n", "\n")
	name := fallbackName
	desc := ""
	if strings.HasPrefix(text, "---\n") {
		if end := strings.Index(text[4:], "\n---"); end >= 0 {
			fm := text[4 : 4+end]
			for _, line := range strings.Split(fm, "\n") {
				kv := strings.SplitN(line, ":", 2)
				if len(kv) != 2 {
					continue
				}
				k := strings.ToLower(strings.TrimSpace(kv[0]))
				v := strings.Trim(strings.TrimSpace(kv[1]), `"'`)
				switch k {
				case "name":
					if v != "" {
						name = v
					}
				case "description":
					if v != "" {
						desc = v
					}
				}
			}
		}
	}
	return strings.TrimSpace(name), strings.TrimSpace(strings.ReplaceAll(desc, "\n", " "))
}
