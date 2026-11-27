package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type BaseRow struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	Project    string `json:"project"`
	Status     string `json:"status"`
	Folder     string `json:"folder"`
	RelPath    string `json:"rel_path"`
	Tags       string `json:"tags,omitempty"`
	Guardrails int    `json:"guardrails"`
	CodeLinks  int    `json:"code_links"`
	Summary    string `json:"summary,omitempty"`
}

type BaseFileItem struct {
	Name    string `json:"name"`
	RelPath string `json:"rel_path"`
	Content string `json:"content"`
}

type BasePayload struct {
	Rows      []BaseRow      `json:"rows"`
	BaseFiles []BaseFileItem `json:"base_files"`
	Statuses  []string       `json:"statuses"`
}

func (s *Store) BuildVaultBasePayload(vaultRoot, project, statusFilter, search string) (BasePayload, error) {
	absVault, _ := filepath.Abs(vaultRoot)

	guardCounts := map[string]int{}
	grows, err := s.db.Query(`SELECT source_path, COUNT(*) FROM guardrails GROUP BY source_path`)
	if err == nil {
		for grows.Next() {
			var p string
			var c int
			if grows.Scan(&p, &c) == nil {
				guardCounts[p] = c
			}
		}
		grows.Close()
	}

	codeCounts := map[string]int{}
	crows, err := s.db.Query(`SELECT src_id, COUNT(*) FROM edges WHERE rel = 'documents_code' AND dst_id != '' GROUP BY src_id`)
	if err == nil {
		for crows.Next() {
			var id string
			var c int
			if crows.Scan(&id, &c) == nil {
				codeCounts[id] = c
			}
		}
		crows.Close()
	}

	nrows, err := s.db.Query(`
		SELECT id, name, title, project, path, summary, tags, status
		FROM nodes
		WHERE kind = 'note' AND (id LIKE 'note:%' OR id LIKE 'canvas:%' OR id LIKE 'pdf:%')
		ORDER BY project COLLATE NOCASE ASC, title COLLATE NOCASE ASC
	`)
	if err != nil {
		return BasePayload{}, err
	}
	defer nrows.Close()

	projTrim := strings.ToLower(strings.TrimSpace(project))
	statTrim := strings.ToLower(strings.TrimSpace(statusFilter))
	searchTrim := strings.ToLower(strings.TrimSpace(search))

	statusSet := map[string]bool{"Active": true, "In Progress": true, "Planned": true, "Completed": true}
	rows := []BaseRow{}

	for nrows.Next() {
		var r BaseRow
		var absPath string
		if nrows.Scan(&r.ID, &r.Name, &r.Title, &r.Project, &absPath, &r.Summary, &r.Tags, &r.Status) != nil {
			continue
		}
		if strings.HasPrefix(r.ID, "canvas:") {
			r.Kind = "canvas"
		} else if strings.HasPrefix(r.ID, "pdf:") {
			r.Kind = "pdf"
		} else {
			r.Kind = "note"
		}
		if strings.TrimSpace(r.Status) == "" {
			r.Status = "Active"
		}
		statusSet[r.Status] = true

		if projTrim != "" && !strings.Contains(strings.ToLower(r.Project), projTrim) {
			continue
		}
		if statTrim != "" && !strings.EqualFold(r.Status, statTrim) {
			continue
		}
		if searchTrim != "" {
			hay := strings.ToLower(r.Title + " " + r.Project + " " + r.Tags + " " + r.Summary)
			if !strings.Contains(hay, searchTrim) {
				continue
			}
		}

		if rel, rerr := filepath.Rel(absVault, absPath); rerr == nil && !strings.HasPrefix(rel, "..") {
			r.RelPath = filepath.ToSlash(rel)
			dir := filepath.ToSlash(filepath.Dir(rel))
			if dir != "." {
				r.Folder = dir
			}
		} else {
			r.RelPath = filepath.Base(absPath)
		}
		r.Guardrails = guardCounts[absPath]
		r.CodeLinks = codeCounts[r.ID]
		rows = append(rows, r)
	}

	var baseFiles []BaseFileItem
	if strings.TrimSpace(vaultRoot) != "" {
		_ = filepath.WalkDir(absVault, func(path string, d os.DirEntry, werr error) error {
			if werr != nil {
				return nil
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "Arsip Handoff" {
					if path != absVault {
						return filepath.SkipDir
					}
				}
				return nil
			}
			if strings.HasSuffix(strings.ToLower(d.Name()), ".base") {
				if raw, rerr := os.ReadFile(path); rerr == nil {
					rel, _ := filepath.Rel(absVault, path)
					baseFiles = append(baseFiles, BaseFileItem{
						Name:    strings.TrimSuffix(d.Name(), filepath.Ext(d.Name())),
						RelPath: filepath.ToSlash(rel),
						Content: string(raw),
					})
				}
			}
			return nil
		})
	}

	var statuses []string
	for st := range statusSet {
		statuses = append(statuses, st)
	}

	return BasePayload{
		Rows:      rows,
		BaseFiles: baseFiles,
		Statuses:  statuses,
	}, nil
}

// ProjectStatusDigest returns a ultra-lean (<80 token) roadmap & canvas summary for AI session_boot.
func (s *Store) ProjectStatusDigest(project string) []map[string]string {
	q := `SELECT id, title, project, status FROM nodes WHERE kind = 'note' AND (id LIKE 'note:%' OR id LIKE 'canvas:%')`
	var args []any
	if strings.TrimSpace(project) != "" {
		q += ` AND project LIKE ? COLLATE NOCASE`
		args = append(args, "%"+project+"%")
	}
	q += ` ORDER BY CASE WHEN id LIKE 'canvas:%' THEN 0 ELSE 1 END, title ASC LIMIT 18`

	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var out []map[string]string
	for rows.Next() {
		var id, title, proj, st string
		if rows.Scan(&id, &title, &proj, &st) == nil {
			if st == "" {
				st = "Active"
			}
			kind := "note"
			if strings.HasPrefix(id, "canvas:") {
				kind = "canvas"
			}
			out = append(out, map[string]string{
				"kind":    kind,
				"title":   title,
				"project": proj,
				"status":  st,
			})
		}
	}
	return out
}

// BuildStandardBaseYAML generates a declarative .base view YAML file.
func BuildStandardBaseYAML(viewName, project, statusFilter string) string {
	if strings.TrimSpace(viewName) == "" {
		viewName = "Project Tracker"
	}
	var conds []string
	conds = append(conds, `'file.ext == "md"'`)
	if strings.TrimSpace(project) != "" {
		conds = append(conds, fmt.Sprintf(`'project == %q'`, strings.TrimSpace(project)))
	}
	if strings.TrimSpace(statusFilter) != "" {
		conds = append(conds, fmt.Sprintf(`'status == %q'`, strings.TrimSpace(statusFilter)))
	}

	var b strings.Builder
	b.WriteString("filters:\n  and:\n")
	for _, c := range conds {
		b.WriteString("    - " + c + "\n")
	}
	b.WriteString("\nproperties:\n")
	b.WriteString("  note.project:\n    displayName: \"Project\"\n")
	b.WriteString("  note.status:\n    displayName: \"Status\"\n\n")
	b.WriteString("views:\n")
	b.WriteString(fmt.Sprintf("  - type: table\n    name: %q\n", viewName))
	b.WriteString("    sort:\n      - property: status\n        direction: ASC\n      - property: file.name\n        direction: ASC\n")
	b.WriteString("    order:\n      - file.name\n      - project\n      - status\n      - file.folder\n")
	b.WriteString("  - type: kanban\n    name: \"Status Board\"\n")
	b.WriteString("    groupBy:\n      property: note.status\n      direction: ASC\n")
	b.WriteString("    groupOrder:\n      - Planned\n      - In Progress\n      - Active\n      - Completed\n")
	b.WriteString("    order:\n      - file.name\n      - project\n")
	return b.String()
}

func UpdateMarkdownFrontmatterStatus(rawMarkdown, newStatus string) string {
	newStatus = strings.TrimSpace(newStatus)
	if newStatus == "" {
		return rawMarkdown
	}
	if strings.HasPrefix(rawMarkdown, "---\n") {
		if end := strings.Index(rawMarkdown[4:], "\n---\n"); end >= 0 {
			fm := rawMarkdown[4 : 4+end]
			rest := rawMarkdown[4+end+5:]
			lines := strings.Split(fm, "\n")
			replaced := false
			for i, l := range lines {
				if strings.HasPrefix(strings.ToLower(strings.TrimSpace(l)), "status:") {
					lines[i] = fmt.Sprintf("status: %s", newStatus)
					replaced = true
					break
				}
			}
			if !replaced {
				lines = append(lines, fmt.Sprintf("status: %s", newStatus))
			}
			return "---\n" + strings.Join(lines, "\n") + "\n---\n" + rest
		}
	}
	return fmt.Sprintf("---\nstatus: %s\n---\n\n%s", newStatus, rawMarkdown)
}

type AutocompleteItem struct {
	Value   string `json:"value"`
	Label   string `json:"label"`
	Kind    string `json:"kind"`
	Project string `json:"project,omitempty"`
}

// SuggestAutocomplete returns ultra-fast inline completion candidates for [[WikiLinks]] and `CodeSymbols`.
func (s *Store) SuggestAutocomplete(mode, query, project string, limit int) []AutocompleteItem {
	if limit <= 0 || limit > 20 {
		limit = 8
	}
	q := strings.TrimSpace(query)
	proj := strings.TrimSpace(project)
	out := []AutocompleteItem{}

	if mode == "note" {
		sqlStr := `
			SELECT name, title, project
			FROM nodes
			WHERE kind = 'note' AND (id LIKE 'note:%' OR id LIKE 'canvas:%' OR id LIKE 'pdf:%')
		`
		var args []any
		if q != "" {
			sqlStr += ` AND (title LIKE ? COLLATE NOCASE OR name LIKE ? COLLATE NOCASE)`
			args = append(args, "%"+q+"%", "%"+q+"%")
		}
		if proj != "" {
			sqlStr += ` ORDER BY CASE WHEN project LIKE ? COLLATE NOCASE THEN 0 ELSE 1 END, LENGTH(title) ASC LIMIT ?`
			args = append(args, "%"+proj+"%", limit)
		} else {
			sqlStr += ` ORDER BY LENGTH(title) ASC LIMIT ?`
			args = append(args, limit)
		}
		rows, err := s.db.Query(sqlStr, args...)
		if err != nil {
			return out
		}
		defer rows.Close()
		seen := map[string]bool{}
		for rows.Next() {
			var name, title, p string
			if rows.Scan(&name, &title, &p) == nil && !seen[name] {
				seen[name] = true
				out = append(out, AutocompleteItem{
					Value:   name,
					Label:   title,
					Kind:    "note",
					Project: p,
				})
			}
		}
		return out
	}

	// Code AST symbol completion (`FunctionName`, `TableName`, `/api/route`)
	sqlStr := `
		SELECT name, kind, project
		FROM nodes
		WHERE kind IN ('function', 'type', 'table', 'endpoint')
	`
	var args []any
	if q != "" {
		sqlStr += ` AND name LIKE ? COLLATE NOCASE`
		args = append(args, q+"%")
	}
	if proj != "" {
		sqlStr += ` ORDER BY CASE WHEN project LIKE ? COLLATE NOCASE THEN 0 ELSE 1 END, LENGTH(name) ASC LIMIT ?`
		args = append(args, "%"+proj+"%", limit)
	} else {
		sqlStr += ` ORDER BY LENGTH(name) ASC LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.Query(sqlStr, args...)
	if err != nil {
		return out
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var name, kind, p string
		if rows.Scan(&name, &kind, &p) == nil && !seen[name] {
			seen[name] = true
			out = append(out, AutocompleteItem{
				Value:   name,
				Label:   name,
				Kind:    kind,
				Project: p,
			})
		}
	}
	return out
}
