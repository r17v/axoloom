package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	_ "modernc.org/sqlite"
)

type Store struct {
	db     *sql.DB
	dbPath string
}

type Node struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	Project    string `json:"project"`
	Path       string `json:"path"`
	LineStart  int    `json:"line_start,omitempty"`
	LineEnd    int    `json:"line_end,omitempty"`
	Summary    string `json:"summary,omitempty"`
	Body       string `json:"body,omitempty"`
	Tags       string `json:"tags,omitempty"`
	Complexity string `json:"complexity,omitempty"`
	Layer      string `json:"layer,omitempty"`
	Status     string `json:"status,omitempty"`
}

type Edge struct {
	SrcID   string  `json:"src_id"`
	DstName string  `json:"dst_name"`
	DstID   string  `json:"dst_id,omitempty"`
	Rel     string  `json:"rel"`
	Path    string  `json:"path"`
	Line    int     `json:"line,omitempty"`
	Weight  float64 `json:"weight,omitempty"`
}

type Guardrail struct {
	Project    string `json:"project"`
	SourcePath string `json:"source_path"`
	Title      string `json:"title"`
	Body       string `json:"body"`
}

type Directive struct {
	ID            int64  `json:"id"`
	Scope         string `json:"scope"`
	Category      string `json:"category"`
	Kind          string `json:"kind,omitempty"`
	Status        string `json:"status,omitempty"`
	Title         string `json:"title"`
	Body          string `json:"body"`
	Source        string `json:"source"`
	EvidencePaths string `json:"evidence_paths,omitempty"`
	SupersededBy  int64  `json:"superseded_by,omitempty"`
	ValidFrom     string `json:"valid_from,omitempty"`
	ValidTo       string `json:"valid_to,omitempty"`
	HitCount      int    `json:"hit_count,omitempty"`
	LastUsedAt    string `json:"last_used_at,omitempty"`
	UpdatedAt     string `json:"updated_at"`
}

type LayerRecord struct {
	ID          string   `json:"id"`
	Project     string   `json:"project"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	NodeIDs     []string `json:"node_ids"`
}

type TourStep struct {
	ID          string   `json:"id"`
	Project     string   `json:"project"`
	Order       int      `json:"order"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	NodeIDs     []string `json:"node_ids"`
}

type Stats struct {
	DBPath     string         `json:"db_path"`
	Files      int            `json:"files"`
	Notes      int            `json:"notes"`
	CodeNodes  int            `json:"code_nodes"`
	Edges      int            `json:"edges"`
	Guardrails int            `json:"guardrails"`
	Directives int            `json:"directives"`
	Episodes   int            `json:"episodes"`
	Layers     int            `json:"layers"`
	Tours      int            `json:"tours"`
	ByKind     map[string]int `json:"by_kind"`
}

type CrawlStats struct {
	SeedNodes         int `json:"seed_nodes"`
	HopsTraversed     int `json:"hops_traversed"`
	ActivatedSynapses int `json:"activated_synapses"`
}

type ContextPacket struct {
	Query            string      `json:"query"`
	Project          string      `json:"project,omitempty"`
	EstimatedTokens  int         `json:"estimated_tokens"`
	RawCorpusTokens  int         `json:"raw_corpus_tokens"`
	CompressionRatio float64     `json:"compression_ratio"`
	TokenBudget      int         `json:"token_budget"`
	Crawl            CrawlStats  `json:"crawl"`
	ActivatedIDs     []string    `json:"activated_ids,omitempty"`
	Directives       []Directive `json:"directives,omitempty"`
	Guardrails       []Guardrail `json:"guardrails,omitempty"`
	Notes            []NoteHit   `json:"notes,omitempty"`
	CodeSymbols      []CodeHit   `json:"code_symbols,omitempty"`
}

type NoteHit struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Project    string   `json:"project,omitempty"`
	Status     string   `json:"status,omitempty"`
	Path       string   `json:"path"`
	Summary    string   `json:"summary"`
	Hop        int      `json:"hop"`
	Via        string   `json:"via,omitempty"`
	Confidence string   `json:"confidence,omitempty"`
	Backlinks  []string `json:"backlinks,omitempty"`
}

type CodeHit struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Name       string   `json:"name"`
	Project    string   `json:"project,omitempty"`
	Path       string   `json:"path"`
	LineStart  int      `json:"line_start"`
	LineEnd    int      `json:"line_end"`
	Summary    string   `json:"summary,omitempty"`
	Complexity string   `json:"complexity,omitempty"`
	Layer      string   `json:"layer,omitempty"`
	Hop        int      `json:"hop"`
	Via        string   `json:"via,omitempty"`
	Confidence string   `json:"confidence,omitempty"`
	Callers    []string `json:"callers,omitempty"`
}

type BlastReport struct {
	Target       string    `json:"target"`
	MatchedNodes []Node    `json:"matched_nodes"`
	Callers      []CodeHit `json:"callers"`
	Importers    []string  `json:"importers"`
	RelatedTests []string  `json:"related_tests"`
	LinkedNotes  []NoteHit `json:"linked_notes"`
}

func Open(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create index dir: %w", err)
	}
	dsn := dbPath
	if !strings.Contains(dsn, "?") {
		dsn += "?_pragma=busy_timeout(30000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, dbPath: dbPath}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

const schemaVersion = 2

func (s *Store) migrate() error {
	var ver int
	_ = s.db.QueryRow(`PRAGMA user_version`).Scan(&ver)
	if ver >= schemaVersion {
		return nil
	}
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS files (
			path TEXT PRIMARY KEY,
			scope TEXT NOT NULL,
			sha256 TEXT NOT NULL,
			indexed_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS guardrails (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project TEXT NOT NULL,
			source_path TEXT NOT NULL,
			title TEXT NOT NULL,
			body TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_guardrails_project ON guardrails(project);`,
		`CREATE INDEX IF NOT EXISTS idx_guardrails_path ON guardrails(source_path);`,
		`CREATE TABLE IF NOT EXISTS nodes (
			id TEXT PRIMARY KEY,
			kind TEXT NOT NULL,
			name TEXT NOT NULL,
			title TEXT NOT NULL,
			project TEXT NOT NULL,
			path TEXT NOT NULL,
			line_start INTEGER NOT NULL DEFAULT 0,
			line_end INTEGER NOT NULL DEFAULT 0,
			summary TEXT NOT NULL DEFAULT '',
			body TEXT NOT NULL DEFAULT '',
			tags TEXT NOT NULL DEFAULT '',
			complexity TEXT NOT NULL DEFAULT '',
			layer TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE INDEX IF NOT EXISTS idx_nodes_path ON nodes(path);`,
		`CREATE INDEX IF NOT EXISTS idx_nodes_name ON nodes(name COLLATE NOCASE);`,
		`CREATE INDEX IF NOT EXISTS idx_nodes_title ON nodes(title COLLATE NOCASE);`,
		`CREATE INDEX IF NOT EXISTS idx_nodes_project ON nodes(project COLLATE NOCASE);`,
		`CREATE TABLE IF NOT EXISTS edges (
			src_id TEXT NOT NULL,
			dst_name TEXT NOT NULL,
			dst_id TEXT NOT NULL DEFAULT '',
			rel TEXT NOT NULL,
			path TEXT NOT NULL,
			line INTEGER NOT NULL DEFAULT 0,
			weight REAL NOT NULL DEFAULT 1.0,
			PRIMARY KEY (src_id, dst_name, rel, line)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_edges_dst_name ON edges(dst_name COLLATE NOCASE);`,
		`CREATE INDEX IF NOT EXISTS idx_edges_dst_id ON edges(dst_id);`,
		`CREATE TABLE IF NOT EXISTS layers (
			id TEXT PRIMARY KEY,
			project TEXT NOT NULL,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			node_ids TEXT NOT NULL DEFAULT '[]',
			source_path TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE INDEX IF NOT EXISTS idx_layers_project ON layers(project COLLATE NOCASE);`,
		`CREATE TABLE IF NOT EXISTS tours (
			id TEXT PRIMARY KEY,
			project TEXT NOT NULL,
			step_order INTEGER NOT NULL DEFAULT 1,
			title TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			node_ids TEXT NOT NULL DEFAULT '[]',
			source_path TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE INDEX IF NOT EXISTS idx_tours_project ON tours(project COLLATE NOCASE);`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS nodes_fts USING fts5(
			node_id UNINDEXED,
			kind,
			name,
			title,
			project,
			summary,
			body,
			tags,
			tokenize = 'porter unicode61'
		);`,
	}
	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("migrate schema: %w", err)
		}
	}

	// Idempotent column migrations for existing databases
	alterStmts := []string{
		`ALTER TABLE nodes ADD COLUMN complexity TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE nodes ADD COLUMN layer TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE nodes ADD COLUMN status TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE edges ADD COLUMN weight REAL NOT NULL DEFAULT 1.0;`,
	}
	for _, aq := range alterStmts {
		_, _ = s.db.Exec(aq)
	}
	if ver < 1 {
		// Purge deprecated external shadow nodes once when upgrading legacy v0 DBs
		_, _ = s.db.Exec(`DELETE FROM nodes_fts WHERE node_id LIKE 'ua:%'`)
		_, _ = s.db.Exec(`DELETE FROM nodes WHERE id LIKE 'ua:%' OR kind = 'concept'`)
		_, _ = s.db.Exec(`DELETE FROM edges WHERE src_id LIKE 'ua:%' OR dst_id LIKE 'ua:%'`)
		_, _ = s.db.Exec(`DELETE FROM layers WHERE id LIKE 'ua:%' OR id LIKE 'layer:%'`)
		_, _ = s.db.Exec(`DELETE FROM tours WHERE id LIKE 'tour:%'`)
		_, _ = s.db.Exec(`DELETE FROM files WHERE scope LIKE 'ua:%'`)
	}
	if err := s.migrateDirectives(); err != nil {
		return err
	}
	if err := s.migrateEpisodes(); err != nil {
		return err
	}
	if _, err := s.db.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		return fmt.Errorf("set schema version: %w", err)
	}
	return nil
}

func (s *Store) FileHash(path string) (string, bool) {
	var sum string
	err := s.db.QueryRow(`SELECT sha256 FROM files WHERE path = ?`, path).Scan(&sum)
	if err != nil {
		return "", false
	}
	return sum, true
}

func (s *Store) ReplaceFileIndex(path, scope, sha256 string, nodes []Node, edges []Edge, guards []Guardrail) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM nodes_fts WHERE node_id IN (SELECT id FROM nodes WHERE path = ?)`, path); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM nodes WHERE path = ?`, path); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM edges WHERE path = ?`, path); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM guardrails WHERE source_path = ?`, path); err != nil {
		return err
	}

	stmtNode, err := tx.Prepare(`INSERT OR REPLACE INTO nodes(id, kind, name, title, project, path, line_start, line_end, summary, body, tags, complexity, layer, status) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmtNode.Close()

	stmtDelFTS, err := tx.Prepare(`DELETE FROM nodes_fts WHERE node_id = ?`)
	if err != nil {
		return err
	}
	defer stmtDelFTS.Close()

	stmtFTS, err := tx.Prepare(`INSERT INTO nodes_fts(node_id, kind, name, title, project, summary, body, tags) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmtFTS.Close()

	for _, n := range nodes {
		if _, err := stmtNode.Exec(n.ID, n.Kind, n.Name, n.Title, n.Project, n.Path, n.LineStart, n.LineEnd, n.Summary, n.Body, n.Tags, n.Complexity, n.Layer, n.Status); err != nil {
			return err
		}
		if _, err := stmtDelFTS.Exec(n.ID); err != nil {
			return err
		}
		if _, err := stmtFTS.Exec(n.ID, n.Kind, n.Name, n.Title, n.Project, n.Summary, n.Body, n.Tags); err != nil {
			return err
		}
	}

	stmtEdge, err := tx.Prepare(`INSERT OR IGNORE INTO edges(src_id, dst_name, dst_id, rel, path, line, weight) VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmtEdge.Close()
	for _, e := range edges {
		w := e.Weight
		if w <= 0 {
			w = defaultEdgeWeight(e.Rel)
		}
		if _, err := stmtEdge.Exec(e.SrcID, e.DstName, e.DstID, e.Rel, e.Path, e.Line, w); err != nil {
			return err
		}
	}

	stmtGuard, err := tx.Prepare(`INSERT INTO guardrails(project, source_path, title, body) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmtGuard.Close()
	for _, g := range guards {
		if _, err := stmtGuard.Exec(g.Project, g.SourcePath, g.Title, g.Body); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(`INSERT OR REPLACE INTO files(path, scope, sha256, indexed_at) VALUES (?, ?, ?, ?)`,
		path, scope, sha256, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) SaveBlueprint(sourcePath, project string, layers []LayerRecord, tours []TourStep) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	_, _ = tx.Exec(`DELETE FROM layers WHERE source_path = ?`, sourcePath)
	_, _ = tx.Exec(`DELETE FROM tours WHERE source_path = ?`, sourcePath)

	stmtL, err := tx.Prepare(`INSERT OR REPLACE INTO layers(id, project, name, description, node_ids, source_path) VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmtL.Close()
	for _, l := range layers {
		rawIDs, _ := json.Marshal(l.NodeIDs)
		if _, err := stmtL.Exec(l.ID, project, l.Name, l.Description, string(rawIDs), sourcePath); err != nil {
			return err
		}
	}

	stmtT, err := tx.Prepare(`INSERT OR REPLACE INTO tours(id, project, step_order, title, description, node_ids, source_path) VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmtT.Close()
	for _, t := range tours {
		rawIDs, _ := json.Marshal(t.NodeIDs)
		if _, err := stmtT.Exec(t.ID, project, t.Order, t.Title, t.Description, string(rawIDs), sourcePath); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func defaultEdgeWeight(rel string) float64 {
	switch rel {
	case "documents_code":
		return 0.95
	case "queries_table":
		return 0.92
	case "provides_endpoint", "calls_endpoint":
		return 0.90
	case "wikilink", "cites", "related":
		return 0.82
	case "calls":
		return 0.74
	case "contains", "exports", "categorized_under":
		return 0.68
	default:
		return 0.58
	}
}

// ResolveEdges links symbolic dst_name edges to concrete node IDs in O(N+E) time using in-memory hash maps + indexed batch updates,
// preferring same-project targets to prevent cross-repository symbol collisions.
func (s *Store) ResolveEdges() error {
	type cand struct {
		id      string
		kind    string
		project string
		pathLen int
	}
	byKey := map[string][]cand{}
	nodeProj := map[string]string{}
	addCand := func(k string, c cand) {
		k = strings.ToLower(strings.TrimSpace(k))
		if k == "" {
			return
		}
		byKey[k] = append(byKey[k], c)
	}

	nrows, err := s.db.Query(`SELECT id, kind, name, title, project, LENGTH(path) FROM nodes`)
	if err != nil {
		return err
	}
	for nrows.Next() {
		var id, kind, name, title, proj string
		var plen int
		if nrows.Scan(&id, &kind, &name, &title, &proj, &plen) == nil {
			nodeProj[id] = proj
			c := cand{id: id, kind: kind, project: proj, pathLen: plen}
			addCand(name, c)
			if !strings.EqualFold(title, name) {
				addCand(title, c)
			}
			if kind == "file" {
				if stem := strings.TrimSuffix(name, filepath.Ext(name)); stem != "" && stem != name {
					addCand(stem, c)
				}
				if stemTitle := strings.TrimSuffix(title, filepath.Ext(title)); stemTitle != "" && stemTitle != title {
					addCand(stemTitle, c)
				}
			}
		}
	}
	nrows.Close()

	type unresolvedEdge struct {
		rowID   int64
		srcID   string
		dstName string
		rel     string
	}
	var pending []unresolvedEdge
	erows, err := s.db.Query(`SELECT rowid, src_id, dst_name, rel FROM edges WHERE dst_id = ''`)
	if err != nil {
		return err
	}
	for erows.Next() {
		var u unresolvedEdge
		if erows.Scan(&u.rowID, &u.srcID, &u.dstName, &u.rel) == nil {
			pending = append(pending, u)
		}
	}
	erows.Close()
	if len(pending) == 0 {
		return nil
	}

	pickBest := func(list []cand, rel, srcProject string) string {
		bestID := ""
		bestRank := 99
		bestLen := 1 << 30
		for _, c := range list {
			rank := 4
			switch {
			case rel == "wikilink" && c.kind == "note":
				rank = 0
			case rel == "imports" && c.kind == "file":
				rank = 0
			case rel == "queries_table" && c.kind == "table":
				rank = 0
			case (rel == "calls_endpoint" || rel == "provides_endpoint") && c.kind == "endpoint":
				rank = 0
			case rel == "documents_code" && c.kind != "note" && c.kind != "concept":
				rank = 0
			case c.kind != "concept":
				rank = 2
			}
			// Prefer same-project definitions for code/doc references
			if srcProject != "" && !strings.EqualFold(c.project, srcProject) && rel != "wikilink" {
				rank += 1
			}
			if rank < bestRank || (rank == bestRank && c.pathLen < bestLen) {
				bestRank = rank
				bestLen = c.pathLen
				bestID = c.id
			}
		}
		return bestID
	}

	// Resolve all edges purely in RAM (memoized by srcProject|rel|dstName) before acquiring a brief write tx
	type edgeUpdate struct {
		rowID int64
		dstID string
	}
	cache := map[string]string{}
	updates := make([]edgeUpdate, 0, len(pending)/2)
	for _, u := range pending {
		sp := nodeProj[u.srcID]
		key := sp + "|" + u.rel + "|" + strings.ToLower(strings.TrimSpace(u.dstName))
		targetID, ok := cache[key]
		if !ok {
			if cands := byKey[strings.ToLower(strings.TrimSpace(u.dstName))]; len(cands) > 0 {
				targetID = pickBest(cands, u.rel, sp)
			}
			cache[key] = targetID
		}
		if targetID != "" {
			updates = append(updates, edgeUpdate{rowID: u.rowID, dstID: targetID})
		}
	}
	if len(updates) == 0 {
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`UPDATE edges SET dst_id = ? WHERE rowid = ?`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, upd := range updates {
		if _, err := stmt.Exec(upd.dstID, upd.rowID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) PruneMissingFiles() (int, error) {
	rows, err := s.db.Query(`SELECT path FROM files`)
	if err != nil {
		return 0, err
	}
	var stale []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err == nil {
			if _, statErr := os.Stat(p); os.IsNotExist(statErr) {
				stale = append(stale, p)
			}
		}
	}
	rows.Close()
	for _, p := range stale {
		_ = s.DeleteFileIndex(p)
	}
	return len(stale), nil
}

func (s *Store) DeleteFileIndex(absPath string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stmts := []struct {
		query string
		arg   string
	}{
		{`DELETE FROM nodes_fts WHERE node_id IN (SELECT id FROM nodes WHERE path = ?)`, absPath},
		{`DELETE FROM nodes WHERE path = ?`, absPath},
		{`DELETE FROM edges WHERE path = ?`, absPath},
		{`DELETE FROM guardrails WHERE source_path = ?`, absPath},
		{`DELETE FROM layers WHERE source_path = ?`, absPath},
		{`DELETE FROM tours WHERE source_path = ?`, absPath},
		{`DELETE FROM files WHERE path = ?`, absPath},
	}
	for _, st := range stmts {
		if _, err := tx.Exec(st.query, st.arg); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Stats() (Stats, error) {
	st := Stats{DBPath: s.dbPath, ByKind: map[string]int{}}
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM files`).Scan(&st.Files)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM edges`).Scan(&st.Edges)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM guardrails`).Scan(&st.Guardrails)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM directives WHERE status = 'active'`).Scan(&st.Directives)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM episodes`).Scan(&st.Episodes)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM layers`).Scan(&st.Layers)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM tours`).Scan(&st.Tours)

	_ = s.db.QueryRow(`SELECT COUNT(*) FROM nodes WHERE kind = 'note' AND id LIKE 'note:%'`).Scan(&st.Notes)
	rows, err := s.db.Query(`SELECT kind, COUNT(*) FROM nodes WHERE NOT (kind = 'note' AND id LIKE 'ua:%') AND kind != 'concept' GROUP BY kind`)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var c int
		if err := rows.Scan(&k, &c); err == nil {
			st.ByKind[k] = c
			if k != "note" {
				st.CodeNodes += c
			}
		}
	}
	st.ByKind["note"] = st.Notes
	return st, nil
}

func (s *Store) ListGuardrails(project string, limit int) ([]Guardrail, error) {
	if limit <= 0 {
		limit = 10
	}
	var rows *sql.Rows
	var err error
	if p := strings.TrimSpace(project); p != "" {
		rows, err = s.db.Query(`SELECT project, source_path, title, body FROM guardrails WHERE LOWER(TRIM(project)) = LOWER(?) LIMIT ?`, p, limit)
	} else {
		rows, err = s.db.Query(`SELECT project, source_path, title, body FROM guardrails LIMIT ?`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Guardrail
	for rows.Next() {
		var g Guardrail
		if err := rows.Scan(&g.Project, &g.SourcePath, &g.Title, &g.Body); err == nil {
			out = append(out, g)
		}
	}
	return out, nil
}

var ftsTokenRe = regexp.MustCompile(`[A-Za-z0-9_]{2,}`)

func splitIdentifierSubtokens(tok string) []string {
	var out []string
	lowerFull := strings.ToLower(tok)
	for _, seg := range strings.Split(tok, "_") {
		if len(seg) < 2 {
			continue
		}
		start := 0
		for i := 1; i < len(seg); i++ {
			prev := seg[i-1]
			curr := seg[i]
			nextLower := i+1 < len(seg) && seg[i+1] >= 'a' && seg[i+1] <= 'z'
			isUpper := curr >= 'A' && curr <= 'Z'
			prevLowerOrDigit := (prev >= 'a' && prev <= 'z') || (prev >= '0' && prev <= '9')
			prevUpper := prev >= 'A' && prev <= 'Z'
			if isUpper && (prevLowerOrDigit || (prevUpper && nextLower)) {
				part := strings.ToLower(seg[start:i])
				if len(part) >= 3 && part != lowerFull {
					out = append(out, part)
				}
				start = i
			}
		}
		if start < len(seg) {
			part := strings.ToLower(seg[start:])
			if len(part) >= 3 && part != lowerFull {
				out = append(out, part)
			}
		}
	}
	return out
}

func buildFTSQuery(raw string) string {
	tokens := ftsTokenRe.FindAllString(raw, 12)
	if len(tokens) == 0 {
		return ""
	}
	seen := map[string]bool{}
	parts := make([]string, 0, len(tokens)*2)
	addTok := func(t string) {
		lt := strings.ToLower(t)
		if lt == "" || seen[lt] {
			return
		}
		seen[lt] = true
		parts = append(parts, fmt.Sprintf(`"%s"*`, lt))
	}
	for _, t := range tokens {
		addTok(t)
		for _, sub := range splitIdentifierSubtokens(t) {
			addTok(sub)
		}
	}
	return strings.Join(parts, " OR ")
}

var semanticStopwords = map[string]bool{
	"about": true, "after": true, "an": true, "and": true, "are": true,
	"before": true, "for": true, "from": true, "how": true, "into": true,
	"that": true, "the": true, "this": true, "to": true, "what": true,
	"when": true, "where": true, "which": true, "with": true,
}

func semanticQueryTerms(raw string) []string {
	seen := map[string]bool{}
	var out []string
	for _, token := range ftsTokenRe.FindAllString(strings.ToLower(raw), 16) {
		for _, term := range append([]string{token}, splitIdentifierSubtokens(token)...) {
			term = strings.ToLower(term)
			if len(term) < 3 || semanticStopwords[term] || seen[term] {
				continue
			}
			seen[term] = true
			out = append(out, term)
		}
	}
	return out
}

func queryMentionsSchema(terms []string) bool {
	for _, term := range terms {
		switch term {
		case "table", "tables", "sql", "column", "columns", "schema", "migration", "migrations":
			return true
		}
	}
	return false
}

type scoredNodeCandidate struct {
	node  Node
	score float64
}

func (s *Store) semanticCodeCandidates(project string, terms []string) []scoredNodeCandidate {
	if len(terms) == 0 {
		return nil
	}
	ftsTerms := make([]string, 0, len(terms))
	for _, t := range terms {
		ftsTerms = append(ftsTerms, fmt.Sprintf(`"%s"*`, t))
	}
	query := `
		SELECT n.id, n.kind, n.name, n.title, n.project, n.path, n.line_start, n.line_end, n.summary, n.body, n.complexity, n.layer, n.status
		FROM nodes_fts f
		JOIN nodes n ON n.id = f.node_id
		WHERE nodes_fts MATCH ? AND n.kind IN ('function', 'endpoint', 'type', 'table')
	`
	args := []any{strings.Join(ftsTerms, " OR ")}
	if project != "" {
		query += ` AND LOWER(TRIM(n.project)) = LOWER(?)`
		args = append(args, project)
	}
	query += ` ORDER BY bm25(nodes_fts) LIMIT 200`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()

	allowTables := queryMentionsSchema(terms)
	var candidates []scoredNodeCandidate
	maxRaw := 0.0
	for rows.Next() {
		var n Node
		if rows.Scan(&n.ID, &n.Kind, &n.Name, &n.Title, &n.Project, &n.Path, &n.LineStart, &n.LineEnd, &n.Summary, &n.Body, &n.Complexity, &n.Layer, &n.Status) != nil {
			continue
		}
		if n.Kind == "table" && !allowTables {
			continue
		}
		name := strings.ToLower(n.Name + " " + n.Title)
		meta := strings.ToLower(n.Path + " " + n.Summary)
		body := strings.ToLower(n.Body)
		matched := 0
		rawScore := 0.0
		for _, term := range terms {
			hit := false
			if strings.Contains(name, term) {
				rawScore += 3.0
				hit = true
			}
			if strings.Contains(meta, term) {
				rawScore += 1.1
				hit = true
			}
			if strings.Contains(body, term) {
				rawScore += 0.6
				hit = true
			}
			if hit {
				matched++
			}
		}
		if matched >= 2 || rawScore >= 3.0 {
			if rawScore > maxRaw {
				maxRaw = rawScore
			}
			candidates = append(candidates, scoredNodeCandidate{node: n, score: rawScore})
		}
	}
	if len(candidates) == 0 || maxRaw <= 0 {
		return nil
	}
	// Normalize into [0.65, 1.55] so heuristic term hits never overwhelm exact symbol matches (2.60)
	for i := range candidates {
		norm := 0.65 + (candidates[i].score/maxRaw)*0.90
		if norm > 1.55 {
			norm = 1.55
		}
		candidates[i].score = norm
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].node.Kind < candidates[j].node.Kind
	})
	if len(candidates) > 10 {
		candidates = candidates[:10]
	}
	return candidates
}

// EstimateTokens returns a conservative deterministic token proxy (ceil(bytes / 3.2)).
func EstimateTokens(s string) int {
	return (len(s)*10 + 31) / 32
}

func estimateTokens(s string) int {
	return EstimateTokens(s)
}

// TruncateUTF8 shortens s to at most maxBytes without splitting a multi-byte UTF-8 rune.
func TruncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	if maxBytes <= 3 {
		cut := maxBytes
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		return s[:cut]
	}
	cut := maxBytes - 3
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return strings.TrimRight(s[:cut], " \t\n\r") + "..."
}

func sameProjectScope(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func enforcePacketBudget(pkt *ContextPacket, budget int) {
	if budget <= 0 {
		return
	}
	measure := func() int {
		raw, err := json.Marshal(pkt)
		if err != nil {
			return pkt.EstimatedTokens
		}
		return EstimateTokens(string(raw))
	}

	if measure() <= budget {
		pkt.EstimatedTokens = measure()
		return
	}

	// Step 1: Shed redundant activated_ids list first
	pkt.ActivatedIDs = nil
	if measure() <= budget {
		pkt.EstimatedTokens = measure()
		return
	}

	// Step 2: Trim lower-ranked tail notes, symbols, directives, and guardrails
	for measure() > budget && len(pkt.Notes) > 1 {
		pkt.Notes = pkt.Notes[:len(pkt.Notes)-1]
	}
	for measure() > budget && len(pkt.CodeSymbols) > 1 {
		pkt.CodeSymbols = pkt.CodeSymbols[:len(pkt.CodeSymbols)-1]
	}
	for measure() > budget && len(pkt.Directives) > 1 {
		pkt.Directives = pkt.Directives[:len(pkt.Directives)-1]
	}
	for measure() > budget && len(pkt.Guardrails) > 1 {
		pkt.Guardrails = pkt.Guardrails[:len(pkt.Guardrails)-1]
	}

	// Step 3: Trim verbose text fields inside remaining top items safely on UTF-8 rune boundaries
	for i := range pkt.Notes {
		pkt.Notes[i].Backlinks = nil
	}
	for round := 0; round < 6 && measure() > budget; round++ {
		changed := false
		for i := range pkt.Guardrails {
			if len(pkt.Guardrails[i].Body) > 48 {
				pkt.Guardrails[i].Body = TruncateUTF8(pkt.Guardrails[i].Body, len(pkt.Guardrails[i].Body)/2)
				changed = true
			}
		}
		for i := range pkt.Directives {
			if len(pkt.Directives[i].Body) > 40 {
				pkt.Directives[i].Body = TruncateUTF8(pkt.Directives[i].Body, len(pkt.Directives[i].Body)/2)
				changed = true
			}
		}
		for i := range pkt.Notes {
			if len(pkt.Notes[i].Summary) > 32 {
				pkt.Notes[i].Summary = TruncateUTF8(pkt.Notes[i].Summary, len(pkt.Notes[i].Summary)/2)
				changed = true
			}
		}
		for i := range pkt.CodeSymbols {
			if len(pkt.CodeSymbols[i].Callers) > 0 {
				pkt.CodeSymbols[i].Callers = nil
				changed = true
			}
			if len(pkt.CodeSymbols[i].Summary) > 32 {
				pkt.CodeSymbols[i].Summary = TruncateUTF8(pkt.CodeSymbols[i].Summary, len(pkt.CodeSymbols[i].Summary)/2)
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	// Step 4: Last-resort item shedding for extremely small budgets
	if measure() > budget && len(pkt.Notes) > 0 {
		pkt.Notes = nil
	}
	if measure() > budget && len(pkt.Directives) > 0 {
		pkt.Directives = nil
	}
	if measure() > budget && len(pkt.Guardrails) > 0 {
		pkt.Guardrails = nil
	}
	if measure() > budget && len(pkt.CodeSymbols) > 0 {
		pkt.CodeSymbols = nil
	}
	pkt.EstimatedTokens = measure()
}

// BuildContextPacket performs 3-Hop Cortical Spreading Activation across Markdown notes,
// synthesized architectural summaries, AST functions, API endpoints, and SQL tables.
func (s *Store) BuildContextPacket(query, project string, budget int) (ContextPacket, error) {
	if budget <= 0 {
		budget = 1500
	}
	proj := strings.TrimSpace(project)
	pkt := ContextPacket{
		Query:       query,
		Project:     proj,
		TokenBudget: budget,
	}
	used := 30

	dirCap := budget / 4
	if dirCap < 30 {
		dirCap = 30
	}
	dirs, _ := s.ListDirectives(proj)
	for _, d := range dirs {
		avail := dirCap - (used - 30)
		if avail < 16 {
			break
		}
		if estimateTokens(d.Title+" "+d.Body)+12 > avail {
			maxBodyBytes := (avail - estimateTokens(d.Title) - 12) * 3
			if maxBodyBytes < 24 {
				if len(pkt.Directives) > 0 {
					break
				}
				maxBodyBytes = 24
			}
			d.Body = TruncateUTF8(d.Body, maxBodyBytes)
		}
		cost := 12 + estimateTokens(d.Title+" "+d.Body)
		if used+cost > budget && len(pkt.Directives) > 0 {
			break
		}
		pkt.Directives = append(pkt.Directives, d)
		used += cost
	}

	guardCap := budget * 2 / 5
	if guardCap < 50 {
		guardCap = 50
	}
	guards, _ := s.ListGuardrails(proj, 6)
	for _, g := range guards {
		avail := guardCap
		if rem := budget - used; rem < avail {
			avail = rem
		}
		if avail < 20 {
			break
		}
		if estimateTokens(g.Title+" "+g.Body)+16 > avail {
			maxBodyBytes := (avail - estimateTokens(g.Title) - 16) * 3
			if maxBodyBytes < 24 {
				if len(pkt.Guardrails) > 0 {
					break
				}
				maxBodyBytes = 24
			}
			g.Body = TruncateUTF8(g.Body, maxBodyBytes)
		}
		cost := 16 + estimateTokens(g.Title+" "+g.Body)
		if used+cost > budget && len(pkt.Guardrails) > 0 {
			break
		}
		pkt.Guardrails = append(pkt.Guardrails, g)
		used += cost
	}

	ftsQ := buildFTSQuery(query)
	if ftsQ == "" {
		pkt.EstimatedTokens = used
		enforcePacketBudget(&pkt, budget)
		return pkt, nil
	}

	type activationState struct {
		node  Node
		score float64
		hop   int
		via   string
	}
	activated := map[string]*activationState{}
	var frontier []string

	// Hop 0a: Direct Exact Symbol Match (highest priority so exact functions/types asked by name
	// are never buried beneath generic Markdown notes or high-degree tables during spreading activation).
	directTokens := ftsTokenRe.FindAllString(query, 12)
	seenDirect := map[string]bool{}
	for _, tok := range directTokens {
		if len(tok) < 4 {
			continue
		}
		lt := strings.ToLower(tok)
		if seenDirect[lt] {
			continue
		}
		seenDirect[lt] = true
		dSQL := `
			SELECT id, kind, name, title, project, path, line_start, line_end, summary, body, complexity, layer, status
			FROM nodes
			WHERE kind IN ('function', 'type', 'endpoint', 'table')
			  AND name = ? COLLATE NOCASE
		`
		dArgs := []any{tok}
		if proj != "" {
			dSQL += ` AND LOWER(TRIM(project)) = LOWER(?)`
			dArgs = append(dArgs, proj)
		}
		dSQL += ` ORDER BY CASE WHEN kind = 'function' THEN 0 WHEN kind = 'endpoint' THEN 1 WHEN kind = 'type' THEN 2 ELSE 3 END LIMIT 4`
		if drows, derr := s.db.Query(dSQL, dArgs...); derr == nil {
			for drows.Next() {
				var n Node
				if drows.Scan(&n.ID, &n.Kind, &n.Name, &n.Title, &n.Project, &n.Path, &n.LineStart, &n.LineEnd, &n.Summary, &n.Body, &n.Complexity, &n.Layer, &n.Status) == nil {
					if _, exists := activated[n.ID]; !exists {
						baseScore := 2.60
						if n.Kind == "table" {
							baseScore = 1.90
						}
						activated[n.ID] = &activationState{
							node:  n,
							score: baseScore,
							hop:   0,
							via:   "exact symbol match",
						}
						frontier = append(frontier, n.ID)
					}
				}
			}
			drows.Close()
		}
	}

	// Hop 0b: FTS5 BM25 Seed Neurons (Notes + Code/UA Symbols)
	seedSpecs := []struct {
		kindCond string
		limit    int
		base     float64
	}{
		{"n.kind = 'note'", 6, 1.15},
		{"n.kind != 'note'", 10, 1.0},
	}

	for _, sp := range seedSpecs {
		qSQL := fmt.Sprintf(`
			SELECT n.id, n.kind, n.name, n.title, n.project, n.path, n.line_start, n.line_end, n.summary, n.body, n.complexity, n.layer, n.status
			FROM nodes_fts f
			JOIN nodes n ON n.id = f.node_id
			WHERE nodes_fts MATCH ? AND %s
		`, sp.kindCond)
		args := []any{ftsQ}
		if proj != "" {
			qSQL += ` AND LOWER(TRIM(n.project)) = LOWER(?)`
			args = append(args, proj)
		}
		qSQL += fmt.Sprintf(` ORDER BY bm25(nodes_fts) LIMIT %d`, sp.limit)

		rows, err := s.db.Query(qSQL, args...)
		if err != nil {
			continue
		}
		rank := 0
		for rows.Next() {
			var n Node
			if rows.Scan(&n.ID, &n.Kind, &n.Name, &n.Title, &n.Project, &n.Path, &n.LineStart, &n.LineEnd, &n.Summary, &n.Body, &n.Complexity, &n.Layer, &n.Status) == nil {
				if _, exists := activated[n.ID]; !exists {
					score := sp.base - float64(rank)*0.04
					activated[n.ID] = &activationState{
						node:  n,
						score: score,
						hop:   0,
						via:   "fts5 seed",
					}
					frontier = append(frontier, n.ID)
				}
				rank++
			}
		}
		rows.Close()
	}

	// Rank free-text queries against indexed identifier terms & summaries (in-DB, bounded).
	for _, candidate := range s.semanticCodeCandidates(proj, semanticQueryTerms(query)) {
		if existing, ok := activated[candidate.node.ID]; ok {
			combined := existing.score + candidate.score*0.35
			if existing.via != "exact symbol match" && combined > 1.85 {
				combined = 1.85
			}
			existing.score = combined
			continue
		}
		activated[candidate.node.ID] = &activationState{
			node: candidate.node, score: candidate.score, hop: 0, via: "semantic in-db match",
		}
		frontier = append(frontier, candidate.node.ID)
	}

	// Hop 0c: Substring fallback for CamelCase / snake_case queries when FTS5 yields no code symbols
	hasCodeSeed := false
	for _, st := range activated {
		if st.node.Kind != "note" && st.node.Kind != "article" && st.node.Kind != "topic" {
			hasCodeSeed = true
			break
		}
	}
	if !hasCodeSeed {
		subTokens := append([]string{}, directTokens...)
		for _, tok := range directTokens {
			subTokens = append(subTokens, splitIdentifierSubtokens(tok)...)
		}
		for _, tok := range subTokens {
			if len(tok) < 4 {
				continue
			}
			fSQL := `
				SELECT id, kind, name, title, project, path, line_start, line_end, summary, body, complexity, layer, status
				FROM nodes
				WHERE kind IN ('function', 'endpoint', 'type', 'table')
				  AND name LIKE '%' || ? || '%' COLLATE NOCASE
			`
			fArgs := []any{tok}
			if proj != "" {
				fSQL += ` AND LOWER(TRIM(project)) = LOWER(?)`
				fArgs = append(fArgs, proj)
			}
			fSQL += ` ORDER BY CASE WHEN kind = 'function' THEN 0 WHEN kind = 'endpoint' THEN 1 WHEN kind = 'type' THEN 2 ELSE 3 END, LENGTH(name) ASC LIMIT 6`
			if frows, ferr := s.db.Query(fSQL, fArgs...); ferr == nil {
				for frows.Next() {
					var n Node
					if frows.Scan(&n.ID, &n.Kind, &n.Name, &n.Title, &n.Project, &n.Path, &n.LineStart, &n.LineEnd, &n.Summary, &n.Body, &n.Complexity, &n.Layer, &n.Status) == nil {
						if _, exists := activated[n.ID]; !exists {
							activated[n.ID] = &activationState{
								node:  n,
								score: 1.35,
								hop:   0,
								via:   "symbol substring match",
							}
							frontier = append(frontier, n.ID)
						}
					}
				}
				frows.Close()
			}
			if len(activated) >= 8 {
				break
			}
		}
	}

	pkt.Crawl.SeedNodes = len(frontier)
	maxHopReached := 0
	synapseCount := 0

	// Hops 1..3: Spreading Activation along weighted outgoing & incoming synapses
	decayPerHop := 0.68
	for hop := 1; hop <= 3 && len(frontier) > 0; hop++ {
		var nextFrontier []string
		for _, curID := range frontier {
			cur := activated[curID]
			if cur == nil || cur.score < 0.22 {
				continue
			}

			// Outgoing synapses (documents_code, queries_table, calls_endpoint, wikilink, calls)
			orows, err := s.db.Query(`
				SELECT n.id, n.kind, n.name, n.title, n.project, n.path, n.line_start, n.line_end, n.summary, n.body, n.complexity, n.layer, n.status, e.rel, e.weight
				FROM edges e
				JOIN nodes n ON n.id = e.dst_id
				WHERE e.src_id = ? AND e.dst_id != ''
				ORDER BY e.weight DESC
				LIMIT 10
			`, curID)
			if err == nil {
				for orows.Next() {
					var nb Node
					var rel string
					var w float64
					if orows.Scan(&nb.ID, &nb.Kind, &nb.Name, &nb.Title, &nb.Project, &nb.Path, &nb.LineStart, &nb.LineEnd, &nb.Summary, &nb.Body, &nb.Complexity, &nb.Layer, &nb.Status, &rel, &w) == nil {
						if proj != "" && !sameProjectScope(nb.Project, proj) {
							continue
						}
						synapseCount++
						propScore := cur.score * decayPerHop * maxFloat(w, 0.5)
						if propScore < 0.20 {
							continue
						}
						if propScore > 1.85 {
							propScore = 1.85
						}
						if existing, ok := activated[nb.ID]; ok {
							existing.score += propScore * 0.35
							if existing.hop > 0 && existing.score > 1.85 {
								existing.score = 1.85
							}
						} else if len(activated) < 72 {
							activated[nb.ID] = &activationState{
								node:  nb,
								score: propScore,
								hop:   hop,
								via:   fmt.Sprintf("hop %d via %s (%s)", hop, cur.node.Name, rel),
							}
							nextFrontier = append(nextFrontier, nb.ID)
							if hop > maxHopReached {
								maxHopReached = hop
							}
						}
					}
				}
				orows.Close()
			}

			// Incoming high-signal synapses (notes documenting this symbol, or callers invoking this endpoint/table)
			if hop <= 2 {
				irows, err := s.db.Query(`
					SELECT n.id, n.kind, n.name, n.title, n.project, n.path, n.line_start, n.line_end, n.summary, n.body, n.complexity, n.layer, n.status, e.rel, e.weight
					FROM edges e
					JOIN nodes n ON n.id = e.src_id
					WHERE e.dst_id = ? AND e.rel IN ('documents_code', 'queries_table', 'calls_endpoint', 'provides_endpoint', 'wikilink')
					ORDER BY e.weight DESC
					LIMIT 6
				`, curID)
				if err == nil {
					for irows.Next() {
						var nb Node
						var rel string
						var w float64
						if irows.Scan(&nb.ID, &nb.Kind, &nb.Name, &nb.Title, &nb.Project, &nb.Path, &nb.LineStart, &nb.LineEnd, &nb.Summary, &nb.Body, &nb.Complexity, &nb.Layer, &nb.Status, &rel, &w) == nil {
							if proj != "" && !sameProjectScope(nb.Project, proj) {
								continue
							}
							synapseCount++
							propScore := cur.score * decayPerHop * maxFloat(w, 0.55)
							if propScore > 1.85 {
								propScore = 1.85
							}
							if existing, ok := activated[nb.ID]; ok {
								existing.score += propScore * 0.3
								if existing.hop > 0 && existing.score > 1.85 {
									existing.score = 1.85
								}
							} else if len(activated) < 72 {
								activated[nb.ID] = &activationState{
									node:  nb,
									score: propScore,
									hop:   hop,
									via:   fmt.Sprintf("hop %d <- %s (%s)", hop, cur.node.Name, rel),
								}
								nextFrontier = append(nextFrontier, nb.ID)
								if hop > maxHopReached {
									maxHopReached = hop
								}
							}
						}
					}
					irows.Close()
				}
			}
		}
		frontier = nextFrontier
	}

	pkt.Crawl.HopsTraversed = maxHopReached
	pkt.Crawl.ActivatedSynapses = synapseCount

	ranked := make([]*activationState, 0, len(activated))
	for _, st := range activated {
		ranked = append(ranked, st)
	}
	sort.Slice(ranked, func(i, j int) bool {
		iExact := ranked[i].via == "exact symbol match"
		jExact := ranked[j].via == "exact symbol match"
		if iExact != jExact {
			return iExact
		}
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		return ranked[i].hop < ranked[j].hop
	})

	touchedFiles := map[string]bool{}
	for _, item := range ranked {
		n := item.node
		conf := "EXTRACTED"
		if strings.Contains(item.via, "documents_code") {
			conf = "INFERRED"
		}
		if n.Kind == "note" || n.Kind == "article" || n.Kind == "topic" {
			summary := truncateStr(n.Summary, 180)
			if summary == "" && len(n.Body) > 0 {
				summary = truncateStr(n.Body, 180)
			}
			backlinks := s.noteBacklinks(n.ID, n.Name)
			if len(backlinks) > 3 {
				backlinks = backlinks[:3]
			}
			// Account for serialized JSON field keys + backlinks + activated_ids overhead honestly
			cost := 28 + estimateTokens(n.ID+" "+n.Title+" "+n.Path+" "+summary+" "+item.via+" "+strings.Join(backlinks, " "))
			if used+cost > budget {
				continue
			}
			if n.Path != "" {
				touchedFiles[n.Path] = true
			}
			pkt.Notes = append(pkt.Notes, NoteHit{
				ID:         n.ID,
				Title:      n.Title,
				Project:    n.Project,
				Status:     n.Status,
				Path:       n.Path,
				Summary:    summary,
				Hop:        item.hop,
				Via:        item.via,
				Confidence: conf,
				Backlinks:  backlinks,
			})
			pkt.ActivatedIDs = append(pkt.ActivatedIDs, n.ID)
			used += cost
		} else {
			callers := s.symbolCallers(n.Name, n.ID, 6)
			summary := truncateStr(n.Summary, 140)
			cost := 24 + estimateTokens(n.ID+" "+n.Name+" "+n.Path+" "+summary+" "+item.via+" "+strings.Join(callers, " "))
			if used+cost > budget {
				continue
			}
			if n.Path != "" {
				touchedFiles[n.Path] = true
			}
			pkt.CodeSymbols = append(pkt.CodeSymbols, CodeHit{
				ID:         n.ID,
				Kind:       n.Kind,
				Name:       n.Name,
				Project:    n.Project,
				Path:       n.Path,
				LineStart:  n.LineStart,
				LineEnd:    n.LineEnd,
				Summary:    summary,
				Complexity: n.Complexity,
				Layer:      n.Layer,
				Hop:        item.hop,
				Via:        item.via,
				Confidence: conf,
				Callers:    callers,
			})
			pkt.ActivatedIDs = append(pkt.ActivatedIDs, n.ID)
			used += cost
		}
	}

	var rawBytes int64
	for fp := range touchedFiles {
		if info, statErr := os.Stat(fp); statErr == nil {
			rawBytes += info.Size()
		}
	}
	pkt.EstimatedTokens = used
	pkt.RawCorpusTokens = (int(rawBytes)*10 + 31) / 32
	enforcePacketBudget(&pkt, budget)
	if pkt.EstimatedTokens > 0 && pkt.RawCorpusTokens > pkt.EstimatedTokens {
		pkt.CompressionRatio = float64(pkt.RawCorpusTokens) / float64(pkt.EstimatedTokens)
	}
	return pkt, nil
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func (s *Store) BlastRadius(target string) (BlastReport, error) {
	return s.BlastRadiusScoped(target, "")
}

// BlastRadiusScoped traces upstream callers, importers, related unit tests, and linked notes
// for a symbol or file path, optionally locked to a single project scope to prevent cross-project leakage.
func (s *Store) BlastRadiusScoped(target, project string) (BlastReport, error) {
	rep := BlastReport{Target: target}
	q := strings.TrimSpace(target)
	if q == "" {
		return rep, nil
	}
	proj := strings.TrimSpace(project)

	mSQL := `
		SELECT id, kind, name, title, project, path, line_start, line_end, summary, complexity, layer
		FROM nodes
		WHERE (name = ? COLLATE NOCASE
		   OR path LIKE '%' || ?
		   OR title = ? COLLATE NOCASE)
	`
	mArgs := []any{q, q, q}
	if proj != "" {
		mSQL += ` AND LOWER(TRIM(project)) = LOWER(?)`
		mArgs = append(mArgs, proj)
	}
	mSQL += ` ORDER BY CASE WHEN kind = 'function' THEN 0 WHEN kind = 'type' THEN 1 WHEN kind = 'endpoint' THEN 2 WHEN kind = 'table' THEN 3 ELSE 4 END LIMIT 12`

	rows, err := s.db.Query(mSQL, mArgs...)
	if err != nil {
		return rep, err
	}
	var names []string
	var ids []string
	var nodeProjs []string
	for rows.Next() {
		var n Node
		if err := rows.Scan(&n.ID, &n.Kind, &n.Name, &n.Title, &n.Project, &n.Path, &n.LineStart, &n.LineEnd, &n.Summary, &n.Complexity, &n.Layer); err == nil {
			rep.MatchedNodes = append(rep.MatchedNodes, n)
			names = append(names, n.Name)
			ids = append(ids, n.ID)
			nodeProjs = append(nodeProjs, n.Project)
		}
	}
	rows.Close()
	// Fallback to case-insensitive substring symbol match when exact match finds nothing
	if len(rep.MatchedNodes) == 0 && len(q) >= 3 {
		fSQL := `
			SELECT id, kind, name, title, project, path, line_start, line_end, summary, complexity, layer
			FROM nodes
			WHERE kind != 'concept' AND (name LIKE '%' || ? || '%' COLLATE NOCASE OR title LIKE '%' || ? || '%' COLLATE NOCASE)
		`
		fArgs := []any{q, q}
		if proj != "" {
			fSQL += ` AND LOWER(TRIM(project)) = LOWER(?)`
			fArgs = append(fArgs, proj)
		}
		fSQL += ` ORDER BY CASE WHEN kind = 'file' THEN 1 ELSE 0 END, LENGTH(name) ASC LIMIT 8`
		frows, ferr := s.db.Query(fSQL, fArgs...)
		if ferr == nil {
			for frows.Next() {
				var n Node
				if err := frows.Scan(&n.ID, &n.Kind, &n.Name, &n.Title, &n.Project, &n.Path, &n.LineStart, &n.LineEnd, &n.Summary, &n.Complexity, &n.Layer); err == nil {
					rep.MatchedNodes = append(rep.MatchedNodes, n)
					names = append(names, n.Name)
					ids = append(ids, n.ID)
					nodeProjs = append(nodeProjs, n.Project)
				}
			}
			frows.Close()
		}
	}
	if len(names) == 0 {
		names = []string{filepath.Base(q), q}
	}

	seenCallers := map[string]bool{}
	seenTests := map[string]bool{}
	seenImporters := map[string]bool{}
	seenNotes := map[string]bool{}

	for i, nm := range names {
		var targetID string
		var targetProj string
		if i < len(ids) {
			targetID = ids[i]
		}
		if proj != "" {
			targetProj = proj
		} else if i < len(nodeProjs) && nodeProjs[i] != "" {
			targetProj = nodeProjs[i]
		}
		isFileLike := strings.Contains(nm, ".") || strings.Contains(nm, "/")
		eSQL := `
			SELECT n.id, n.kind, n.name, n.project, n.path, e.line, e.rel, n.title, n.summary
			FROM edges e
			JOIN nodes n ON n.id = e.src_id
			WHERE (
				e.dst_name = ? COLLATE NOCASE
				OR (? != '' AND e.dst_id = ?)
				OR (? = 1 AND e.dst_name LIKE '%/' || ?)
			)
		`
		fileFlag := 0
		if isFileLike {
			fileFlag = 1
		}
		eArgs := []any{nm, targetID, targetID, fileFlag, nm}
		if targetProj != "" {
			eSQL += ` AND (LOWER(TRIM(n.project)) = LOWER(?) OR (n.kind = 'note' AND e.dst_id = ? AND ? != ''))`
			eArgs = append(eArgs, targetProj, targetID, targetID)
		}
		eSQL += ` LIMIT 50`

		erows, err := s.db.Query(eSQL, eArgs...)
		if err != nil {
			continue
		}
		for erows.Next() {
			var id, kind, sname, srcProj, p, rel, title, summary string
			var line int
			if err := erows.Scan(&id, &kind, &sname, &srcProj, &p, &line, &rel, &title, &summary); err != nil {
				continue
			}
			if isTestPath(p) && !seenTests[p] {
				seenTests[p] = true
				rep.RelatedTests = append(rep.RelatedTests, fmt.Sprintf("%s:%d", p, line))
			}
			switch {
			case kind == "note":
				if !seenNotes[id] {
					seenNotes[id] = true
					rep.LinkedNotes = append(rep.LinkedNotes, NoteHit{
						ID:      id,
						Title:   title,
						Project: srcProj,
						Path:    p,
						Summary: summary,
					})
				}
			case rel == "imports":
				if !seenImporters[p] {
					seenImporters[p] = true
					rep.Importers = append(rep.Importers, p)
				}
			default:
				key := fmt.Sprintf("%s:%d", p, line)
				if !seenCallers[key] {
					seenCallers[key] = true
					rep.Callers = append(rep.Callers, CodeHit{
						ID:        id,
						Kind:      kind,
						Name:      sname,
						Project:   srcProj,
						Path:      p,
						LineStart: line,
						Summary:   rel,
					})
				}
			}
		}
		erows.Close()
	}

	return rep, nil
}

func (s *Store) noteBacklinks(noteID, noteName string) []string {
	rows, err := s.db.Query(`
		SELECT DISTINCT n.title
		FROM edges e
		JOIN nodes n ON n.id = e.src_id
		WHERE e.rel = 'wikilink' AND (e.dst_id = ? OR e.dst_name = ? COLLATE NOCASE)
		LIMIT 6
	`, noteID, noteName)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if rows.Scan(&t) == nil {
			out = append(out, t)
		}
	}
	return out
}

func (s *Store) symbolCallers(name, id string, limit int) []string {
	rows, err := s.db.Query(`
		SELECT n.id, n.name, COALESCE(NULLIF(f.title, ''), e.path), e.line
		FROM edges e
		JOIN nodes n ON n.id = e.src_id
		LEFT JOIN nodes f ON f.path = e.path AND f.kind = 'file'
		WHERE e.rel IN ('calls', 'queries_table', 'calls_endpoint')
		  AND e.src_id != ?
		  AND (e.dst_name = ? COLLATE NOCASE OR (? != '' AND e.dst_id = ?))
		ORDER BY e.path, e.line
		LIMIT ?
	`, id, name, id, id, limit*8)
	if err != nil {
		return nil
	}
	defer rows.Close()
	seenPaths := map[string]bool{}
	var out []string
	for rows.Next() {
		var callerID, caller, p string
		var line int
		if rows.Scan(&callerID, &caller, &p, &line) == nil {
			if callerID == id || strings.EqualFold(caller, name) || seenPaths[p] {
				continue
			}
			seenPaths[p] = true
			out = append(out, fmt.Sprintf("%s (%s:%d)", caller, p, line))
			if len(out) == limit {
				break
			}
		}
	}
	return out
}

func isTestPath(p string) bool {
	base := strings.ToLower(filepath.Base(p))
	return strings.Contains(base, "_test.") ||
		strings.Contains(base, ".test.") ||
		strings.Contains(base, ".spec.") ||
		strings.HasPrefix(base, "test_")
}

func truncateStr(s string, max int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	return TruncateUTF8(s, max)
}
