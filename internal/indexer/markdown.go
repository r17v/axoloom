package indexer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/r17v/axoloom/internal/pdfextract"
	"github.com/r17v/axoloom/internal/store"
)

var (
	wikiLinkRe       = regexp.MustCompile(`\[\[([^\]|#]+)(?:#[^\]|]+)?(?:\|[^\]]+)?\]\]`)
	codeSpanRe       = regexp.MustCompile("`([A-Za-z0-9_./-]{3,80})`")
	calloutRe        = regexp.MustCompile(`^>\s*\[!(important|warning|caution)\]\s*(.*)$`)
	numberedFolderRe = regexp.MustCompile(`^\d+\.\s+`)
)

// VaultIndexOptions configures canonical vault-to-code project mapping during indexing.
type VaultIndexOptions struct {
	Repos          []string
	ProjectAliases map[string]string
}

func IndexVault(st *store.Store, vaultRoot string) (int, error) {
	return IndexVaultWithOptions(st, vaultRoot, VaultIndexOptions{})
}

func IndexVaultWithOptions(st *store.Store, vaultRoot string, opts VaultIndexOptions) (int, error) {
	absRoot, err := filepath.Abs(vaultRoot)
	if err != nil {
		return 0, err
	}
	canonicalByLower := map[string]string{}
	for _, r := range opts.Repos {
		if absR, rerr := filepath.Abs(r); rerr == nil {
			base := filepath.Base(absR)
			if base != "" && base != "." && base != string(filepath.Separator) {
				canonicalByLower[strings.ToLower(base)] = base
			}
		}
	}
	aliasByLower := map[string]string{}
	for k, v := range opts.ProjectAliases {
		kl := strings.ToLower(strings.TrimSpace(k))
		vt := strings.TrimSpace(v)
		if kl != "" && vt != "" {
			if canon, ok := canonicalByLower[strings.ToLower(vt)]; ok {
				vt = canon
			}
			aliasByLower[kl] = vt
		}
	}
	resolveProject := func(name string) string {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" {
			return ""
		}
		low := strings.ToLower(trimmed)
		if mapped, ok := aliasByLower[low]; ok {
			return mapped
		}
		if canon, ok := canonicalByLower[low]; ok {
			return canon
		}
		return trimmed
	}

	indexed := 0
	err = filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" || name == "Arsip Handoff" || name == "archive" {
				if path != absRoot {
					return filepath.SkipDir
				}
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext != ".md" && ext != ".canvas" && ext != ".base" && ext != ".pdf" {
			return nil
		}
		if info, ierr := d.Info(); ierr == nil && info.Size() > 16*1024*1024 {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(absRoot, path)
		project := inferNoteProjectResolved(rel, canonicalByLower, aliasByLower)
		sum := sha256Hex(raw) + ":v5:" + project
		if prev, ok := st.FileHash(path); ok && prev == sum {
			return nil
		}

		switch ext {
		case ".md":
			node, edges, guards := parseMarkdownNote(path, rel, project, string(raw))
			if resolved := resolveProject(node.Project); resolved != "" {
				node.Project = resolved
				for i := range guards {
					guards[i].Project = resolved
				}
			}
			if err := st.ReplaceFileIndex(path, "vault", sum, []store.Node{node}, edges, guards); err != nil {
				return err
			}
		case ".canvas":
			node, edges := parseCanvasBoard(path, rel, project, raw)
			if err := st.ReplaceFileIndex(path, "vault", sum, []store.Node{node}, edges, nil); err != nil {
				return err
			}
		case ".base":
			node := parseBaseDefinition(path, rel, project, string(raw))
			if err := st.ReplaceFileIndex(path, "vault", sum, []store.Node{node}, nil, nil); err != nil {
				return err
			}
		case ".pdf":
			node, edges := parsePDFDocument(path, rel, project, raw)
			if err := st.ReplaceFileIndex(path, "vault", sum, []store.Node{node}, edges, nil); err != nil {
				return err
			}
		}
		indexed++
		return nil
	})
	return indexed, err
}

func inferNoteLayer(rel string) string {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) >= 2 && parts[0] != "." && parts[0] != "" {
		return parts[0]
	}
	return "Vault Root"
}

func inferNoteProject(rel string) string {
	return inferNoteProjectResolved(rel, nil, nil)
}

func inferNoteProjectResolved(rel string, canonicalByLower, aliasByLower map[string]string) string {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) < 2 {
		return "root"
	}
	dirs := parts[:len(parts)-1]
	// 1. Prefer explicit alias or exact known repo match walking deepest -> shallowest
	for i := len(dirs) - 1; i >= 0; i-- {
		low := strings.ToLower(strings.TrimSpace(dirs[i]))
		if mapped, ok := aliasByLower[low]; ok {
			return mapped
		}
		if canon, ok := canonicalByLower[low]; ok {
			return canon
		}
	}
	// 2. If deepest dir is a numbered topic subfolder (e.g. "1. Auth") inside a project folder, inherit parent project
	if len(dirs) >= 2 && numberedFolderRe.MatchString(dirs[len(dirs)-1]) && !numberedFolderRe.MatchString(dirs[len(dirs)-2]) {
		return dirs[len(dirs)-2]
	}
	if len(parts) >= 3 {
		return parts[len(parts)-2]
	}
	return parts[0]
}

func parseMarkdownNote(absPath, relPath, defaultProject, content string) (store.Node, []store.Edge, []store.Guardrail) {
	baseName := strings.TrimSuffix(filepath.Base(absPath), filepath.Ext(absPath))
	nodeID := "note:" + filepath.ToSlash(relPath)

	title := baseName
	project := defaultProject
	status := ""
	var tags []string
	body := content

	if strings.HasPrefix(content, "---\n") {
		if end := strings.Index(content[4:], "\n---\n"); end >= 0 {
			fm := content[4 : 4+end]
			body = content[4+end+5:]
			for _, line := range strings.Split(fm, "\n") {
				trimmed := strings.TrimSpace(line)
				lower := strings.ToLower(trimmed)
				switch {
				case strings.HasPrefix(lower, "title:"):
					v := strings.Trim(strings.TrimSpace(trimmed[6:]), `"'`)
					if v != "" {
						title = v
					}
				case strings.HasPrefix(lower, "project:"):
					v := strings.Trim(strings.TrimSpace(trimmed[8:]), `"'`)
					if v != "" {
						project = v
					}
				case strings.HasPrefix(lower, "status:"):
					v := strings.Trim(strings.TrimSpace(trimmed[7:]), `"'`)
					if v != "" {
						status = v
					}
				case strings.HasPrefix(trimmed, "- ") && len(tags) < 16:
					tags = append(tags, strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")))
				}
			}
		}
	}

	lines := strings.Split(body, "\n")
	var summary string
	var guards []store.Guardrail
	var edges []store.Edge
	seenRefs := map[string]bool{}

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "# ") && title == baseName {
			title = strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
		} else if summary == "" && trimmed != "" && !strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, ">") && !strings.HasPrefix(trimmed, "```") && !strings.HasPrefix(trimmed, "---") && !strings.HasPrefix(trimmed, "|") && !strings.HasPrefix(trimmed, "![[") {
			summary = trimmed
			if len(summary) > 260 {
				summary = summary[:260] + "..."
			}
		}

		if m := calloutRe.FindStringSubmatch(strings.ToLower(trimmed)); m != nil {
			rawHead := calloutRe.FindStringSubmatch(trimmed)
			gTitle := strings.TrimSpace(rawHead[2])
			if gTitle == "" {
				gTitle = strings.ToUpper(m[1])
			}
			var gLines []string
			for j := i + 1; j < len(lines); j++ {
				nl := strings.TrimSpace(lines[j])
				if !strings.HasPrefix(nl, ">") {
					break
				}
				clean := strings.TrimSpace(strings.TrimPrefix(nl, ">"))
				if clean != "" {
					gLines = append(gLines, clean)
				}
				i = j
			}
			if len(gLines) > 0 {
				guards = append(guards, store.Guardrail{
					Project:    project,
					SourcePath: absPath,
					Title:      gTitle,
					Body:       strings.Join(gLines, "\n"),
				})
			}
			continue
		}

		for _, wm := range wikiLinkRe.FindAllStringSubmatch(line, -1) {
			target := strings.TrimSpace(wm[1])
			if idx := strings.LastIndex(target, "/"); idx >= 0 {
				target = target[idx+1:]
			}
			if target != "" {
				edges = append(edges, store.Edge{
					SrcID:   nodeID,
					DstName: target,
					Rel:     "wikilink",
					Path:    absPath,
					Line:    i + 1,
				})
			}
		}

		for _, cm := range codeSpanRe.FindAllStringSubmatch(line, -1) {
			tok := strings.TrimSpace(cm[1])
			if looksLikeCodeSymbolOrPath(tok) && !seenRefs[tok] {
				seenRefs[tok] = true
				edges = append(edges, store.Edge{
					SrcID:   nodeID,
					DstName: tok,
					Rel:     "documents_code",
					Path:    absPath,
					Line:    i + 1,
				})
			}
		}
	}

	compactBody := body
	if len(compactBody) > 8000 {
		compactBody = compactBody[:8000]
	}

	node := store.Node{
		ID:        nodeID,
		Kind:      "note",
		Name:      baseName,
		Title:     title,
		Project:   project,
		Path:      absPath,
		LineStart: 1,
		LineEnd:   len(lines),
		Summary:   summary,
		Body:      compactBody,
		Tags:      strings.Join(tags, ","),
		Layer:     inferNoteLayer(relPath),
		Status:    status,
	}
	return node, edges, guards
}

// parseCanvasBoard indexes JSON Canvas 1.0 (.canvas) visual whiteboards directly into FTS5 and Connectome edges
// so AI agents understand visual architecture diagrams in < 120 tokens without vision overhead.
func parseCanvasBoard(absPath, relPath, project string, raw []byte) (store.Node, []store.Edge) {
	baseName := strings.TrimSuffix(filepath.Base(absPath), filepath.Ext(absPath))
	nodeID := "canvas:" + filepath.ToSlash(relPath)

	var doc struct {
		Nodes []struct {
			ID    string `json:"id"`
			Type  string `json:"type"`
			Text  string `json:"text"`
			File  string `json:"file"`
			Label string `json:"label"`
			URL   string `json:"url"`
		} `json:"nodes"`
		Edges []struct {
			FromNode string `json:"fromNode"`
			ToNode   string `json:"toNode"`
			Label    string `json:"label"`
		} `json:"edges"`
	}
	_ = json.Unmarshal(raw, &doc)

	cardLabel := map[string]string{}
	var textParts []string
	var edges []store.Edge
	seenRefs := map[string]bool{}

	for idx, n := range doc.Nodes {
		switch n.Type {
		case "text":
			clean := strings.TrimSpace(n.Text)
			if clean != "" {
				firstLine := strings.TrimLeft(strings.Split(clean, "\n")[0], "# ")
				cardLabel[n.ID] = firstLine
				textParts = append(textParts, clean)
				for _, wm := range wikiLinkRe.FindAllStringSubmatch(clean, -1) {
					t := strings.TrimSpace(wm[1])
					if t != "" {
						edges = append(edges, store.Edge{SrcID: nodeID, DstName: filepath.Base(t), Rel: "wikilink", Path: absPath, Line: idx + 1, Weight: 0.85})
					}
				}
				for _, cm := range codeSpanRe.FindAllStringSubmatch(clean, -1) {
					tok := strings.TrimSpace(cm[1])
					if looksLikeCodeSymbolOrPath(tok) && !seenRefs[tok] {
						seenRefs[tok] = true
						edges = append(edges, store.Edge{SrcID: nodeID, DstName: tok, Rel: "documents_code", Path: absPath, Line: idx + 1, Weight: 0.92})
					}
				}
			}
		case "file":
			if n.File != "" {
				base := strings.TrimSuffix(filepath.Base(n.File), filepath.Ext(n.File))
				cardLabel[n.ID] = base
				textParts = append(textParts, "File card: "+n.File)
				edges = append(edges, store.Edge{SrcID: nodeID, DstName: base, Rel: "wikilink", Path: absPath, Line: idx + 1, Weight: 0.88})
			}
		case "group":
			if n.Label != "" {
				cardLabel[n.ID] = n.Label
				textParts = append(textParts, "Group: "+n.Label)
			}
		case "link":
			if n.URL != "" {
				cardLabel[n.ID] = n.URL
				textParts = append(textParts, "URL: "+n.URL)
			}
		}
	}

	var flowParts []string
	for _, e := range doc.Edges {
		a := cardLabel[e.FromNode]
		b := cardLabel[e.ToNode]
		if a != "" && b != "" {
			if e.Label != "" {
				flowParts = append(flowParts, fmt.Sprintf("%s -[%s]-> %s", a, e.Label, b))
			} else {
				flowParts = append(flowParts, fmt.Sprintf("%s -> %s", a, b))
			}
		}
	}

	summary := fmt.Sprintf("Visual Canvas (%d cards, %d connections)", len(doc.Nodes), len(doc.Edges))
	if len(flowParts) > 0 {
		joined := strings.Join(flowParts, "; ")
		if len(joined) > 200 {
			joined = joined[:200] + "..."
		}
		summary += ": " + joined
	}

	fullBody := strings.Join(append(textParts, flowParts...), "\n")
	if len(fullBody) > 6000 {
		fullBody = fullBody[:6000]
	}

	return store.Node{
		ID:        nodeID,
		Kind:      "note",
		Name:      baseName,
		Title:     baseName + " [Canvas]",
		Project:   project,
		Path:      absPath,
		LineStart: 1,
		LineEnd:   len(doc.Nodes),
		Summary:   summary,
		Body:      fullBody,
		Tags:      "canvas,visual-board",
		Layer:     inferNoteLayer(relPath),
		Status:    "Canvas",
	}, edges
}

func parseBaseDefinition(absPath, relPath, project, content string) store.Node {
	baseName := strings.TrimSuffix(filepath.Base(absPath), filepath.Ext(absPath))
	nodeID := "base:" + filepath.ToSlash(relPath)
	compact := content
	if len(compact) > 4000 {
		compact = compact[:4000]
	}
	return store.Node{
		ID:        nodeID,
		Kind:      "note",
		Name:      baseName,
		Title:     baseName + " [Base]",
		Project:   project,
		Path:      absPath,
		LineStart: 1,
		LineEnd:   strings.Count(content, "\n") + 1,
		Summary:   "Database view definition (.base) for " + project,
		Body:      compact,
		Tags:      "base,database-view",
		Layer:     inferNoteLayer(relPath),
		Status:    "Base",
	}
}

func parsePDFDocument(absPath, relPath, project string, raw []byte) (store.Node, []store.Edge) {
	baseName := strings.TrimSuffix(filepath.Base(absPath), filepath.Ext(absPath))
	nodeID := "pdf:" + filepath.ToSlash(relPath)
	metaTitle, pages, extracted, _ := pdfextract.ExtractText(raw)
	displayTitle := baseName
	if metaTitle != "" {
		displayTitle = metaTitle
	}

	var edges []store.Edge
	seenRefs := map[string]bool{}
	for idx, line := range strings.Split(extracted, "\n") {
		for _, cm := range codeSpanRe.FindAllStringSubmatch(line, -1) {
			tok := strings.TrimSpace(cm[1])
			if looksLikeCodeSymbolOrPath(tok) && !seenRefs[tok] {
				seenRefs[tok] = true
				edges = append(edges, store.Edge{
					SrcID:   nodeID,
					DstName: tok,
					Rel:     "documents_code",
					Path:    absPath,
					Line:    idx + 1,
					Weight:  0.86,
				})
			}
		}
	}

	summary := fmt.Sprintf("PDF document (%d page(s))", pages)
	if trimmed := strings.TrimSpace(strings.ReplaceAll(extracted, "\n", " ")); trimmed != "" {
		if len(trimmed) > 220 {
			trimmed = trimmed[:220] + "..."
		}
		summary = trimmed
	}
	body := extracted
	if len(body) > 8000 {
		body = body[:8000]
	}

	return store.Node{
		ID:        nodeID,
		Kind:      "note",
		Name:      baseName,
		Title:     displayTitle + " [PDF]",
		Project:   project,
		Path:      absPath,
		LineStart: 1,
		LineEnd:   pages,
		Summary:   summary,
		Body:      body,
		Tags:      "pdf,document",
		Layer:     inferNoteLayer(relPath),
		Status:    "PDF",
	}, edges
}

func looksLikeCodeSymbolOrPath(tok string) bool {
	if strings.ContainsAny(tok, " \t=<>") {
		return false
	}
	if strings.Contains(tok, "/") || strings.HasSuffix(tok, ".go") || strings.HasSuffix(tok, ".ts") ||
		strings.HasSuffix(tok, ".tsx") || strings.HasSuffix(tok, ".py") || strings.HasSuffix(tok, ".sql") ||
		strings.HasSuffix(tok, ".dart") {
		return true
	}
	hasUpper := false
	hasLower := false
	for _, r := range tok {
		if r >= 'A' && r <= 'Z' {
			hasUpper = true
		} else if r >= 'a' && r <= 'z' {
			hasLower = true
		}
	}
	if len(tok) >= 4 && ((hasUpper && hasLower) || (hasLower && strings.Contains(tok, "_"))) {
		return true
	}
	return false
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
