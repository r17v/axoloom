package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type Episode struct {
	ID             int64  `json:"id"`
	Project        string `json:"project,omitempty"`
	Device         string `json:"device,omitempty"`
	Kind           string `json:"kind"`
	Task           string `json:"task"`
	RootCause      string `json:"root_cause,omitempty"`
	Solution       string `json:"solution,omitempty"`
	UserCorrection string `json:"user_correction,omitempty"`
	FilesTouched   string `json:"files_touched,omitempty"`
	CommitSHA      string `json:"commit_sha,omitempty"`
	CreatedAt      string `json:"created_at"`
}

func (s *Store) migrateEpisodes() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS episodes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project TEXT NOT NULL DEFAULT '',
			device TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL DEFAULT 'reflection',
			task TEXT NOT NULL,
			root_cause TEXT NOT NULL DEFAULT '',
			solution TEXT NOT NULL DEFAULT '',
			user_correction TEXT NOT NULL DEFAULT '',
			files_touched TEXT NOT NULL DEFAULT '',
			commit_sha TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_episodes_project_created ON episodes(project COLLATE NOCASE, created_at DESC);`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS episodes_fts USING fts5(
			episode_id UNINDEXED,
			project,
			kind,
			task,
			root_cause,
			solution,
			user_correction,
			files_touched,
			tokenize = 'porter unicode61'
		);`,
	}
	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("migrate episodes: %w", err)
		}
	}
	return nil
}

func normalizeEpisodeKind(k string) string {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "session", "handoff", "reflection", "correction":
		return strings.ToLower(strings.TrimSpace(k))
	default:
		return "reflection"
	}
}

func (s *Store) RecordEpisode(ep Episode) (Episode, error) {
	ep.Project = strings.TrimSpace(ep.Project)
	ep.Device = strings.TrimSpace(ep.Device)
	ep.Kind = normalizeEpisodeKind(ep.Kind)
	ep.Task = strings.TrimSpace(ep.Task)
	ep.RootCause = strings.TrimSpace(ep.RootCause)
	ep.Solution = strings.TrimSpace(ep.Solution)
	ep.UserCorrection = strings.TrimSpace(ep.UserCorrection)
	ep.FilesTouched = strings.TrimSpace(ep.FilesTouched)
	ep.CommitSHA = strings.TrimSpace(ep.CommitSHA)
	if ep.Task == "" {
		return Episode{}, fmt.Errorf("episode task is required")
	}
	if ep.CreatedAt == "" {
		ep.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return Episode{}, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec(`
		INSERT INTO episodes (project, device, kind, task, root_cause, solution, user_correction, files_touched, commit_sha, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, ep.Project, ep.Device, ep.Kind, ep.Task, ep.RootCause, ep.Solution, ep.UserCorrection, ep.FilesTouched, ep.CommitSHA, ep.CreatedAt)
	if err != nil {
		return Episode{}, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.Exec(`
		INSERT INTO episodes_fts (episode_id, project, kind, task, root_cause, solution, user_correction, files_touched)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, id, ep.Project, ep.Kind, ep.Task, ep.RootCause, ep.Solution, ep.UserCorrection, ep.FilesTouched); err != nil {
		return Episode{}, err
	}
	if err := tx.Commit(); err != nil {
		return Episode{}, err
	}
	ep.ID = id
	return ep, nil
}

func (s *Store) SearchEpisodes(query, project, kind string, days, limit int) ([]Episode, error) {
	if limit <= 0 {
		limit = 8
	}
	if limit > 25 {
		limit = 25
	}
	proj := strings.TrimSpace(project)
	kFilter := strings.ToLower(strings.TrimSpace(kind))
	since := ""
	if days > 0 {
		since = time.Now().UTC().AddDate(0, 0, -days).Format(time.RFC3339)
	}

	var rows *sql.Rows
	var err error
	ftsQ := buildFTSQuery(query)
	if strings.TrimSpace(query) != "" && ftsQ != "" {
		sqlQ := `
			SELECT e.id, e.project, e.device, e.kind, e.task, e.root_cause, e.solution, e.user_correction, e.files_touched, e.commit_sha, e.created_at
			FROM episodes_fts f
			JOIN episodes e ON e.id = CAST(f.episode_id AS INTEGER)
			WHERE episodes_fts MATCH ?
		`
		args := []any{ftsQ}
		if proj != "" {
			sqlQ += ` AND LOWER(TRIM(e.project)) = LOWER(?)`
			args = append(args, proj)
		}
		if kFilter != "" {
			sqlQ += ` AND LOWER(e.kind) = ?`
			args = append(args, kFilter)
		}
		if since != "" {
			sqlQ += ` AND e.created_at >= ?`
			args = append(args, since)
		}
		sqlQ += ` ORDER BY bm25(episodes_fts), e.created_at DESC LIMIT ?`
		args = append(args, limit)
		rows, err = s.db.Query(sqlQ, args...)
	} else {
		sqlQ := `
			SELECT id, project, device, kind, task, root_cause, solution, user_correction, files_touched, commit_sha, created_at
			FROM episodes
			WHERE 1=1
		`
		args := []any{}
		if proj != "" {
			sqlQ += ` AND LOWER(TRIM(project)) = LOWER(?)`
			args = append(args, proj)
		}
		if kFilter != "" {
			sqlQ += ` AND LOWER(kind) = ?`
			args = append(args, kFilter)
		}
		if since != "" {
			sqlQ += ` AND created_at >= ?`
			args = append(args, since)
		}
		sqlQ += ` ORDER BY created_at DESC, id DESC LIMIT ?`
		args = append(args, limit)
		rows, err = s.db.Query(sqlQ, args...)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Episode{}
	for rows.Next() {
		var ep Episode
		if rows.Scan(&ep.ID, &ep.Project, &ep.Device, &ep.Kind, &ep.Task, &ep.RootCause, &ep.Solution, &ep.UserCorrection, &ep.FilesTouched, &ep.CommitSHA, &ep.CreatedAt) == nil {
			out = append(out, ep)
		}
	}
	return out, nil
}

func (s *Store) FindSimilarCorrections(project, correction string, limit int) ([]Episode, error) {
	corr := strings.TrimSpace(correction)
	if corr == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 10
	}
	ftsQ := buildFTSQuery(corr)
	if ftsQ == "" {
		return nil, nil
	}
	sqlQ := `
		SELECT e.id, e.project, e.device, e.kind, e.task, e.root_cause, e.solution, e.user_correction, e.files_touched, e.commit_sha, e.created_at
		FROM episodes_fts f
		JOIN episodes e ON e.id = CAST(f.episode_id AS INTEGER)
		WHERE episodes_fts MATCH ? AND e.kind = 'correction'
	`
	args := []any{ftsQ}
	if p := strings.TrimSpace(project); p != "" {
		sqlQ += ` AND (LOWER(TRIM(e.project)) = LOWER(?) OR e.project = '')`
		args = append(args, p)
	}
	sqlQ += ` ORDER BY bm25(episodes_fts), e.created_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(sqlQ, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Episode
	for rows.Next() {
		var ep Episode
		if rows.Scan(&ep.ID, &ep.Project, &ep.Device, &ep.Kind, &ep.Task, &ep.RootCause, &ep.Solution, &ep.UserCorrection, &ep.FilesTouched, &ep.CommitSHA, &ep.CreatedAt) == nil {
			out = append(out, ep)
		}
	}
	return out, nil
}
