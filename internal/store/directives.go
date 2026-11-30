package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

func (s *Store) migrateDirectives() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS directives (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			scope TEXT NOT NULL DEFAULT 'global',
			category TEXT NOT NULL DEFAULT 'rule',
			title TEXT NOT NULL,
			body TEXT NOT NULL,
			source TEXT NOT NULL DEFAULT 'user',
			updated_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_directives_scope ON directives(scope COLLATE NOCASE);`,
	}
	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("migrate directives: %w", err)
		}
	}

	var count int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM directives`).Scan(&count)
	if count == 0 {
		now := time.Now().UTC().Format(time.RFC3339)
		defaults := []Directive{
			{
				Scope:    "global",
				Category: "architecture",
				Title:    "Single-Project Context Lock",
				Body:     "Lock onto the active project scope at session start via axoloom_session_boot. Never mix schemas, credentials, or notes from unrelated projects.",
				Source:   "builtin",
			},
			{
				Scope:    "global",
				Category: "workflow",
				Title:    "Verify Against Live Source & Blast Radius",
				Body:     "Inspect actual function signatures, SQL tables, and axoloom_blast_radius callers before editing shared symbols. Documentation never overrides live AST.",
				Source:   "builtin",
			},
			{
				Scope:    "global",
				Category: "workflow",
				Title:    "Quiet-on-Pass Tests & Runtime Proof",
				Body:     "Run test suites without verbose flags so passing logs do not pollute context, then verify real runtime behavior (HTTP, CLI, DB, or DOM) before declaring completion.",
				Source:   "builtin",
			},
			{
				Scope:    "global",
				Category: "security",
				Title:    "Zero-Fabrication & Trust-Boundary Gate",
				Body:     "Compute all math via deterministic scripts, mark unverified facts explicitly as [UNVERIFIED], parameterize SQL queries, and never commit secrets or local user paths.",
				Source:   "builtin",
			},
			{
				Scope:    "global",
				Category: "taste",
				Title:    "Direct Human Prose & Accessible UI Floor",
				Body:     "Write concise answer-first replies free of AI filler cliches or decorative punctuation, while keeping deliverables complete and interactive UI targets >= 44px with visible focus states.",
				Source:   "builtin",
			},
		}
		for _, d := range defaults {
			_, _ = s.db.Exec(
				`INSERT INTO directives (scope, category, title, body, source, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
				d.Scope, d.Category, d.Title, d.Body, d.Source, now,
			)
		}
	}
	return nil
}

func (s *Store) ListDirectives(project string) ([]Directive, error) {
	var rows *sql.Rows
	var err error
	proj := strings.TrimSpace(project)
	if proj != "" {
		rows, err = s.db.Query(`
			SELECT id, scope, category, title, body, source, updated_at
			FROM directives
			WHERE LOWER(TRIM(scope)) = 'global' OR LOWER(TRIM(scope)) = LOWER(?)
			ORDER BY CASE WHEN LOWER(TRIM(scope)) = 'global' THEN 0 ELSE 1 END, id ASC
		`, proj)
	} else {
		rows, err = s.db.Query(`
			SELECT id, scope, category, title, body, source, updated_at
			FROM directives
			ORDER BY CASE WHEN LOWER(scope) = 'global' THEN 0 ELSE 1 END, id ASC
		`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Directive{}
	for rows.Next() {
		var d Directive
		if rows.Scan(&d.ID, &d.Scope, &d.Category, &d.Title, &d.Body, &d.Source, &d.UpdatedAt) == nil {
			out = append(out, d)
		}
	}
	return out, nil
}

func (s *Store) SaveDirective(scope, category, title, body, source string) (Directive, error) {
	scope = strings.TrimSpace(scope)
	if scope == "" {
		scope = "global"
	}
	category = strings.ToLower(strings.TrimSpace(category))
	if category == "" {
		category = "rule"
	}
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if title == "" || body == "" {
		return Directive{}, fmt.Errorf("both title and body are required")
	}
	source = strings.TrimSpace(source)
	if source == "" {
		source = "user"
	}
	now := time.Now().UTC().Format(time.RFC3339)

	var existingID int64
	err := s.db.QueryRow(
		`SELECT id FROM directives WHERE LOWER(scope) = LOWER(?) AND LOWER(title) = LOWER(?) LIMIT 1`,
		scope, title,
	).Scan(&existingID)
	if err == nil && existingID > 0 {
		if _, uerr := s.db.Exec(
			`UPDATE directives SET category = ?, body = ?, source = ?, updated_at = ? WHERE id = ?`,
			category, body, source, now, existingID,
		); uerr != nil {
			return Directive{}, uerr
		}
		return Directive{
			ID:        existingID,
			Scope:     scope,
			Category:  category,
			Title:     title,
			Body:      body,
			Source:    source,
			UpdatedAt: now,
		}, nil
	}

	res, ierr := s.db.Exec(
		`INSERT INTO directives (scope, category, title, body, source, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		scope, category, title, body, source, now,
	)
	if ierr != nil {
		return Directive{}, ierr
	}
	id, _ := res.LastInsertId()
	return Directive{
		ID:        id,
		Scope:     scope,
		Category:  category,
		Title:     title,
		Body:      body,
		Source:    source,
		UpdatedAt: now,
	}, nil
}

func (s *Store) DeleteDirective(id int64) error {
	if id <= 0 {
		return fmt.Errorf("valid directive id is required")
	}
	_, err := s.db.Exec(`DELETE FROM directives WHERE id = ?`, id)
	return err
}
