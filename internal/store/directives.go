package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type DirectiveInput struct {
	Scope         string `json:"scope"`
	Category      string `json:"category"`
	Kind          string `json:"kind"`
	Status        string `json:"status"`
	Title         string `json:"title"`
	Body          string `json:"body"`
	Source        string `json:"source"`
	EvidencePaths string `json:"evidence_paths"`
}

type DirectiveSaveResult struct {
	Directive     Directive   `json:"directive"`
	SupersededID  int64       `json:"superseded_id,omitempty"`
	SimilarActive []Directive `json:"similar_active,omitempty"`
}

const directiveSelectCols = `id, scope, category, kind, status, title, body, source, evidence_paths, superseded_by, valid_from, valid_to, hit_count, last_used_at, updated_at`

func scanDirective(sc interface{ Scan(...any) error }) (Directive, error) {
	var d Directive
	err := sc.Scan(
		&d.ID, &d.Scope, &d.Category, &d.Kind, &d.Status, &d.Title, &d.Body,
		&d.Source, &d.EvidencePaths, &d.SupersededBy, &d.ValidFrom, &d.ValidTo,
		&d.HitCount, &d.LastUsedAt, &d.UpdatedAt,
	)
	return d, err
}

func normalizeDirectiveKind(kind, status, category string) string {
	k := strings.ToLower(strings.TrimSpace(kind))
	if k != "" {
		switch k {
		case "user_profile", "project_fact", "guardrail", "rule", "candidate":
			return k
		}
	}
	if strings.EqualFold(strings.TrimSpace(status), "candidate") {
		return "candidate"
	}
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "soul", "taste":
		return "user_profile"
	case "security":
		return "guardrail"
	default:
		return "rule"
	}
}

func normalizeDirectiveStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "active", "superseded", "archived", "candidate":
		return strings.ToLower(strings.TrimSpace(status))
	default:
		return "active"
	}
}

func (s *Store) migrateDirectives() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS directives (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			scope TEXT NOT NULL DEFAULT 'global',
			category TEXT NOT NULL DEFAULT 'rule',
			kind TEXT NOT NULL DEFAULT 'rule',
			status TEXT NOT NULL DEFAULT 'active',
			title TEXT NOT NULL,
			body TEXT NOT NULL,
			source TEXT NOT NULL DEFAULT 'user',
			evidence_paths TEXT NOT NULL DEFAULT '',
			superseded_by INTEGER NOT NULL DEFAULT 0,
			valid_from TEXT NOT NULL DEFAULT '',
			valid_to TEXT NOT NULL DEFAULT '',
			hit_count INTEGER NOT NULL DEFAULT 0,
			last_used_at TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_directives_scope ON directives(scope COLLATE NOCASE);`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS directives_fts USING fts5(
			directive_id UNINDEXED,
			scope,
			kind,
			category,
			title,
			body,
			tokenize = 'porter unicode61'
		);`,
	}
	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("migrate directives: %w", err)
		}
	}

	alterCols := []string{
		`ALTER TABLE directives ADD COLUMN kind TEXT NOT NULL DEFAULT 'rule';`,
		`ALTER TABLE directives ADD COLUMN status TEXT NOT NULL DEFAULT 'active';`,
		`ALTER TABLE directives ADD COLUMN evidence_paths TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE directives ADD COLUMN superseded_by INTEGER NOT NULL DEFAULT 0;`,
		`ALTER TABLE directives ADD COLUMN valid_from TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE directives ADD COLUMN valid_to TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE directives ADD COLUMN hit_count INTEGER NOT NULL DEFAULT 0;`,
		`ALTER TABLE directives ADD COLUMN last_used_at TEXT NOT NULL DEFAULT '';`,
	}
	for _, aq := range alterCols {
		_, _ = s.db.Exec(aq)
	}
	_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_directives_status ON directives(status);`)
	_, _ = s.db.Exec(`UPDATE directives SET valid_from = updated_at WHERE valid_from = ''`)

	var count int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM directives`).Scan(&count)
	if count == 0 {
		now := time.Now().UTC().Format(time.RFC3339)
		defaults := []Directive{
			{
				Scope:    "global",
				Category: "architecture",
				Kind:     "rule",
				Title:    "Single-Project Context Lock",
				Body:     "Lock onto the active project scope at session start via axoloom_session_boot. Never mix schemas, credentials, or notes from unrelated projects.",
				Source:   "builtin",
			},
			{
				Scope:    "global",
				Category: "workflow",
				Kind:     "rule",
				Title:    "Verify Against Live Source & Blast Radius",
				Body:     "Inspect actual function signatures, SQL tables, and axoloom_blast_radius callers before editing shared symbols. Documentation never overrides live AST.",
				Source:   "builtin",
			},
			{
				Scope:    "global",
				Category: "workflow",
				Kind:     "rule",
				Title:    "Quiet-on-Pass Tests & Runtime Proof",
				Body:     "Run test suites without verbose flags so passing logs do not pollute context, then verify real runtime behavior (HTTP, CLI, DB, or DOM) before declaring completion.",
				Source:   "builtin",
			},
			{
				Scope:    "global",
				Category: "security",
				Kind:     "guardrail",
				Title:    "Zero-Fabrication & Trust-Boundary Gate",
				Body:     "Compute all math via deterministic scripts, mark unverified facts explicitly as [UNVERIFIED], parameterize SQL queries, and never commit secrets or local user paths.",
				Source:   "builtin",
			},
			{
				Scope:    "global",
				Category: "taste",
				Kind:     "user_profile",
				Title:    "Direct Human Prose & Accessible UI Floor",
				Body:     "Write concise answer-first replies free of AI filler cliches or decorative punctuation, while keeping deliverables complete and interactive UI targets >= 44px with visible focus states.",
				Source:   "builtin",
			},
		}
		for _, d := range defaults {
			res, err := s.db.Exec(
				`INSERT INTO directives (scope, category, kind, status, title, body, source, evidence_paths, superseded_by, valid_from, valid_to, hit_count, last_used_at, updated_at) VALUES (?, ?, ?, 'active', ?, ?, ?, '', 0, ?, '', 0, '', ?)`,
				d.Scope, d.Category, d.Kind, d.Title, d.Body, d.Source, now, now,
			)
			if err == nil {
				if id, ierr := res.LastInsertId(); ierr == nil {
					_, _ = s.db.Exec(
						`INSERT INTO directives_fts(directive_id, scope, kind, category, title, body) VALUES (?, ?, ?, ?, ?, ?)`,
						id, d.Scope, d.Kind, d.Category, d.Title, d.Body,
					)
				}
			}
		}
		return nil
	}

	// Backfill directives_fts for active rows absent from the index.
	rows, err := s.db.Query(`
		SELECT id, scope, kind, category, title, body
		FROM directives
		WHERE status = 'active'
		  AND id NOT IN (SELECT CAST(directive_id AS INTEGER) FROM directives_fts)
	`)
	if err == nil {
		var missing []Directive
		for rows.Next() {
			var d Directive
			if rows.Scan(&d.ID, &d.Scope, &d.Kind, &d.Category, &d.Title, &d.Body) == nil {
				missing = append(missing, d)
			}
		}
		rows.Close()
		for _, d := range missing {
			_, _ = s.db.Exec(
				`INSERT INTO directives_fts(directive_id, scope, kind, category, title, body) VALUES (?, ?, ?, ?, ?, ?)`,
				d.ID, d.Scope, d.Kind, d.Category, d.Title, d.Body,
			)
		}
	}
	return nil
}

func (s *Store) ListDirectives(project string) ([]Directive, error) {
	return s.ListDirectivesByStatus(project, "active")
}

func (s *Store) ListDirectivesByStatus(project, status string) ([]Directive, error) {
	var rows *sql.Rows
	var err error
	proj := strings.TrimSpace(project)
	stFilter := strings.ToLower(strings.TrimSpace(status))
	if stFilter == "" {
		stFilter = "active"
	}

	conds := []string{}
	args := []any{}
	if stFilter != "all" {
		conds = append(conds, `status = ?`)
		args = append(args, stFilter)
	}
	if proj != "" {
		conds = append(conds, `(LOWER(TRIM(scope)) = 'global' OR LOWER(TRIM(scope)) = LOWER(?))`)
		args = append(args, proj)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	q := fmt.Sprintf(`
		SELECT %s
		FROM directives
		%s
		ORDER BY CASE WHEN LOWER(TRIM(scope)) = 'global' THEN 0 ELSE 1 END, id ASC
	`, directiveSelectCols, where)
	rows, err = s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Directive{}
	for rows.Next() {
		if d, serr := scanDirective(rows); serr == nil {
			out = append(out, d)
		}
	}
	return out, nil
}

func (s *Store) SaveDirective(scope, category, title, body, source string) (Directive, error) {
	res, err := s.SaveDirectiveEx(DirectiveInput{
		Scope:    scope,
		Category: category,
		Title:    title,
		Body:     body,
		Source:   source,
	})
	return res.Directive, err
}

func (s *Store) SaveDirectiveEx(in DirectiveInput) (DirectiveSaveResult, error) {
	scope := strings.TrimSpace(in.Scope)
	if scope == "" {
		scope = "global"
	}
	category := strings.ToLower(strings.TrimSpace(in.Category))
	if category == "" {
		category = "rule"
	}
	status := normalizeDirectiveStatus(in.Status)
	kind := normalizeDirectiveKind(in.Kind, status, category)
	title := strings.TrimSpace(in.Title)
	body := strings.TrimSpace(in.Body)
	if title == "" || body == "" {
		return DirectiveSaveResult{}, fmt.Errorf("both title and body are required")
	}
	source := strings.TrimSpace(in.Source)
	if source == "" {
		source = "user"
	}
	evidence := strings.TrimSpace(in.EvidencePaths)
	now := time.Now().UTC().Format(time.RFC3339)

	tx, err := s.db.Begin()
	if err != nil {
		return DirectiveSaveResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var existing Directive
	var found bool
	if status == "active" {
		row := tx.QueryRow(
			fmt.Sprintf(`SELECT %s FROM directives WHERE status = 'active' AND LOWER(TRIM(scope)) = LOWER(?) AND LOWER(TRIM(title)) = LOWER(?) ORDER BY id DESC LIMIT 1`, directiveSelectCols),
			scope, title,
		)
		if d, serr := scanDirective(row); serr == nil {
			existing = d
			found = true
		}
	}

	var result DirectiveSaveResult
	if found && existing.Body == body {
		// Identical active directive: update metadata in-place without churning history.
		if _, uerr := tx.Exec(
			`UPDATE directives SET category = ?, kind = ?, source = ?, evidence_paths = ?, updated_at = ? WHERE id = ?`,
			category, kind, source, evidence, now, existing.ID,
		); uerr != nil {
			return DirectiveSaveResult{}, uerr
		}
		_, _ = tx.Exec(`DELETE FROM directives_fts WHERE directive_id = ?`, existing.ID)
		_, _ = tx.Exec(
			`INSERT INTO directives_fts(directive_id, scope, kind, category, title, body) VALUES (?, ?, ?, ?, ?, ?)`,
			existing.ID, scope, kind, category, title, body,
		)
		existing.Category = category
		existing.Kind = kind
		existing.Source = source
		existing.EvidencePaths = evidence
		existing.UpdatedAt = now
		result.Directive = existing
	} else {
		validFrom := now
		if status == "candidate" {
			validFrom = ""
		}
		res, ierr := tx.Exec(
			`INSERT INTO directives (scope, category, kind, status, title, body, source, evidence_paths, superseded_by, valid_from, valid_to, hit_count, last_used_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?, '', 0, '', ?)`,
			scope, category, kind, status, title, body, source, evidence, validFrom, now,
		)
		if ierr != nil {
			return DirectiveSaveResult{}, ierr
		}
		newID, _ := res.LastInsertId()
		if found {
			if _, uerr := tx.Exec(
				`UPDATE directives SET status = 'superseded', valid_to = ?, superseded_by = ?, updated_at = ? WHERE id = ?`,
				now, newID, now, existing.ID,
			); uerr != nil {
				return DirectiveSaveResult{}, uerr
			}
			_, _ = tx.Exec(`DELETE FROM directives_fts WHERE directive_id = ?`, existing.ID)
			result.SupersededID = existing.ID
		}
		if status == "active" {
			_, _ = tx.Exec(`DELETE FROM directives_fts WHERE directive_id = ?`, newID)
			_, _ = tx.Exec(
				`INSERT INTO directives_fts(directive_id, scope, kind, category, title, body) VALUES (?, ?, ?, ?, ?, ?)`,
				newID, scope, kind, category, title, body,
			)
		}
		result.Directive = Directive{
			ID:            newID,
			Scope:         scope,
			Category:      category,
			Kind:          kind,
			Status:        status,
			Title:         title,
			Body:          body,
			Source:        source,
			EvidencePaths: evidence,
			ValidFrom:     validFrom,
			UpdatedAt:     now,
		}
	}

	if err := tx.Commit(); err != nil {
		return DirectiveSaveResult{}, err
	}

	// Detect potential semantic/keyword overlaps in the same scope (best-effort, non-blocking).
	if status == "active" {
		result.SimilarActive = s.findSimilarDirectives(scope, title+" "+body, result.Directive.ID, 3)
	}
	return result, nil
}

func (s *Store) findSimilarDirectives(scope, query string, excludeID int64, limit int) []Directive {
	ftsQ := buildFTSQuery(query)
	if ftsQ == "" {
		return nil
	}
	if limit <= 0 {
		limit = 3
	}
	rows, err := s.db.Query(fmt.Sprintf(`
		SELECT d.%s
		FROM directives_fts f
		JOIN directives d ON d.id = CAST(f.directive_id AS INTEGER)
		WHERE directives_fts MATCH ?
		  AND d.status = 'active'
		  AND d.id != ?
		  AND LOWER(TRIM(d.scope)) = LOWER(?)
		ORDER BY bm25(directives_fts)
		LIMIT ?
	`, strings.ReplaceAll(directiveSelectCols, ", ", ", d.")), ftsQ, excludeID, strings.TrimSpace(scope), limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Directive
	for rows.Next() {
		if d, serr := scanDirective(rows); serr == nil {
			out = append(out, d)
		}
	}
	return out
}

func (s *Store) ApproveDirective(id int64, kind string) (Directive, error) {
	if id <= 0 {
		return Directive{}, fmt.Errorf("valid directive id is required")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.Begin()
	if err != nil {
		return Directive{}, err
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRow(fmt.Sprintf(`SELECT %s FROM directives WHERE id = ?`, directiveSelectCols), id)
	d, err := scanDirective(row)
	if err != nil {
		return Directive{}, fmt.Errorf("directive #%d not found", id)
	}
	newKind := d.Kind
	if strings.TrimSpace(kind) != "" {
		newKind = normalizeDirectiveKind(kind, "active", d.Category)
	} else if newKind == "candidate" || newKind == "" {
		newKind = normalizeDirectiveKind("", "active", d.Category)
	}
	if _, err := tx.Exec(
		`UPDATE directives SET status = 'active', kind = ?, valid_from = ?, valid_to = '', updated_at = ? WHERE id = ?`,
		newKind, now, now, id,
	); err != nil {
		return Directive{}, err
	}
	_, _ = tx.Exec(`DELETE FROM directives_fts WHERE directive_id = ?`, id)
	if _, err := tx.Exec(
		`INSERT INTO directives_fts(directive_id, scope, kind, category, title, body) VALUES (?, ?, ?, ?, ?, ?)`,
		id, d.Scope, newKind, d.Category, d.Title, d.Body,
	); err != nil {
		return Directive{}, err
	}
	if err := tx.Commit(); err != nil {
		return Directive{}, err
	}
	d.Status = "active"
	d.Kind = newKind
	d.ValidFrom = now
	d.ValidTo = ""
	d.UpdatedAt = now
	return d, nil
}

func (s *Store) ArchiveDirective(id int64) error {
	if id <= 0 {
		return fmt.Errorf("valid directive id is required")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(`UPDATE directives SET status = 'archived', valid_to = ?, updated_at = ? WHERE id = ?`, now, now, id)
	if err != nil {
		return err
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		return fmt.Errorf("directive #%d not found", id)
	}
	_, _ = tx.Exec(`DELETE FROM directives_fts WHERE directive_id = ?`, id)
	return tx.Commit()
}

func (s *Store) SupersedeDirective(oldID int64, in DirectiveInput) (DirectiveSaveResult, error) {
	if oldID <= 0 {
		return DirectiveSaveResult{}, fmt.Errorf("valid old directive id is required")
	}
	var oldD Directive
	if d, err := scanDirective(s.db.QueryRow(fmt.Sprintf(`SELECT %s FROM directives WHERE id = ?`, directiveSelectCols), oldID)); err != nil {
		return DirectiveSaveResult{}, fmt.Errorf("directive #%d not found", oldID)
	} else {
		oldD = d
	}
	if strings.TrimSpace(in.Scope) == "" {
		in.Scope = oldD.Scope
	}
	if strings.TrimSpace(in.Category) == "" {
		in.Category = oldD.Category
	}
	if strings.TrimSpace(in.Kind) == "" {
		in.Kind = oldD.Kind
	}
	if strings.TrimSpace(in.Title) == "" {
		in.Title = oldD.Title
	}
	in.Status = "active"
	res, err := s.SaveDirectiveEx(in)
	if err != nil {
		return DirectiveSaveResult{}, err
	}
	if res.Directive.ID != oldID {
		now := time.Now().UTC().Format(time.RFC3339)
		tx, terr := s.db.Begin()
		if terr == nil {
			_, _ = tx.Exec(`UPDATE directives SET status = 'superseded', valid_to = ?, superseded_by = ?, updated_at = ? WHERE id = ?`, now, res.Directive.ID, now, oldID)
			_, _ = tx.Exec(`DELETE FROM directives_fts WHERE directive_id = ?`, oldID)
			_ = tx.Commit()
			res.SupersededID = oldID
		}
	}
	return res, nil
}

func (s *Store) TouchDirectives(ids []int64) {
	if len(ids) == 0 {
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.Begin()
	if err != nil {
		return
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.Prepare(`UPDATE directives SET hit_count = hit_count + 1, last_used_at = ? WHERE id = ? AND status = 'active'`)
	if err != nil {
		return
	}
	defer stmt.Close()
	for _, id := range ids {
		if id > 0 {
			_, _ = stmt.Exec(now, id)
		}
	}
	_ = tx.Commit()
}

func (s *Store) DeleteDirective(id int64) error {
	if id <= 0 {
		return fmt.Errorf("valid directive id is required")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, _ = tx.Exec(`DELETE FROM directives_fts WHERE directive_id = ?`, id)
	if _, err := tx.Exec(`DELETE FROM directives WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}
