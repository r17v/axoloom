package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

type TreeItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Title   string `json:"title"`
	Project string `json:"project"`
	Path    string `json:"path"`
	RelPath string `json:"rel_path"`
	Folder  string `json:"folder"`
	Tags    string `json:"tags,omitempty"`
}

type NoteDetail struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Title       string      `json:"title"`
	Project     string      `json:"project"`
	Path        string      `json:"path"`
	RelPath     string      `json:"rel_path"`
	Tags        string      `json:"tags,omitempty"`
	Layer       string      `json:"layer,omitempty"`
	Content     string      `json:"content"`
	Guardrails  []Guardrail `json:"guardrails,omitempty"`
	Outlinks    []TreeItem  `json:"outlinks,omitempty"`
	Backlinks   []TreeItem  `json:"backlinks,omitempty"`
	CodeSymbols []CodeHit   `json:"code_symbols,omitempty"`
	StaleRefs   []string    `json:"stale_refs,omitempty"`
}

type SearchResults struct {
	Query       string     `json:"query"`
	Notes       []TreeItem `json:"notes"`
	CodeSymbols []CodeHit  `json:"code_symbols"`
}

type GraphNode struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	Project    string `json:"project"`
	Path       string `json:"path"`
	RelPath    string `json:"rel_path,omitempty"`
	LineStart  int    `json:"line_start,omitempty"`
	Summary    string `json:"summary,omitempty"`
	Complexity string `json:"complexity,omitempty"`
	Layer      string `json:"layer,omitempty"`
	Degree     int    `json:"degree"`
	Hop        int    `json:"hop"`
}

type GraphEdge struct {
	Source string  `json:"source"`
	Target string  `json:"target"`
	Rel    string  `json:"rel"`
	Weight float64 `json:"weight"`
}

type ProjectSummary struct {
	Name       string `json:"name"`
	Notes      int    `json:"notes"`
	CodeNodes  int    `json:"code_nodes"`
	Guardrails int    `json:"guardrails"`
	WovenLinks int    `json:"woven_links"`
	Layers     int    `json:"layers"`
}

type RecentFile struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Scope     string `json:"scope"`
	IndexedAt string `json:"indexed_at"`
}

type GraphPayload struct {
	Focus      string           `json:"focus,omitempty"`
	Project    string           `json:"project,omitempty"`
	Nodes      []GraphNode      `json:"nodes"`
	Edges      []GraphEdge      `json:"edges"`
	Projects   []ProjectSummary `json:"projects"`
	Layers     []LayerRecord    `json:"layers,omitempty"`
	Tours      []TourStep       `json:"tours,omitempty"`
	NodeCounts map[string]int   `json:"node_counts"`
	EdgeCounts map[string]int   `json:"edge_counts"`
}

type OverviewPayload struct {
	Stats       Stats            `json:"stats"`
	ByRel       map[string]int   `json:"by_rel"`
	Projects    []ProjectSummary `json:"projects"`
	Layers      []LayerRecord    `json:"layers,omitempty"`
	Tours       []TourStep       `json:"tours,omitempty"`
	TopHubs     []GraphNode      `json:"top_hubs"`
	Guardrails  []Guardrail      `json:"guardrails"`
	RecentFiles []RecentFile     `json:"recent_files"`
}

type PathResult struct {
	From  string      `json:"from"`
	To    string      `json:"to"`
	Found bool        `json:"found"`
	Hops  int         `json:"hops"`
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}

func (s *Store) ListNotesTree(vaultRoot string) ([]TreeItem, error) {
	absVault, _ := filepath.Abs(vaultRoot)
	rows, err := s.db.Query(`
		SELECT id, name, title, project, path, tags
		FROM nodes
		WHERE kind = 'note' AND (id LIKE 'note:%' OR id LIKE 'canvas:%' OR id LIKE 'pdf:%')
		ORDER BY path COLLATE NOCASE ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []TreeItem
	for rows.Next() {
		var it TreeItem
		if err := rows.Scan(&it.ID, &it.Name, &it.Title, &it.Project, &it.Path, &it.Tags); err != nil {
			continue
		}
		rel, relErr := filepath.Rel(absVault, it.Path)
		if relErr != nil || strings.HasPrefix(rel, "..") {
			rel = filepath.Base(it.Path)
		}
		it.RelPath = filepath.ToSlash(rel)
		dir := filepath.ToSlash(filepath.Dir(rel))
		if dir == "." {
			dir = ""
		}
		it.Folder = dir
		items = append(items, it)
	}
	return items, nil
}

func (s *Store) FindNote(vaultRoot, selector string) (*NoteDetail, error) {
	q := strings.TrimSpace(selector)
	if q == "" {
		return nil, fmt.Errorf("empty note selector")
	}
	absVault, _ := filepath.Abs(vaultRoot)

	var n Node
	cleanSel := strings.TrimPrefix(q, "/")
	err := s.db.QueryRow(`
		SELECT id, name, title, project, path, tags, layer
		FROM nodes
		WHERE kind = 'note' AND (id LIKE 'note:%' OR id LIKE 'pdf:%')
		  AND (id = ? OR path = ? OR name = ? COLLATE NOCASE OR title = ? COLLATE NOCASE OR id = 'note:' || ? OR id = 'pdf:' || ?)
		ORDER BY LENGTH(path) ASC
		LIMIT 1
	`, q, q, q, q, cleanSel, cleanSel).Scan(&n.ID, &n.Name, &n.Title, &n.Project, &n.Path, &n.Tags, &n.Layer)
	if err != nil {
		return nil, err
	}

	rel, relErr := filepath.Rel(absVault, n.Path)
	if relErr != nil || strings.HasPrefix(rel, "..") {
		rel = filepath.Base(n.Path)
	}

	det := &NoteDetail{
		ID:      n.ID,
		Name:    n.Name,
		Title:   n.Title,
		Project: n.Project,
		Path:    n.Path,
		RelPath: filepath.ToSlash(rel),
		Tags:    n.Tags,
		Layer:   n.Layer,
	}

	grows, err := s.db.Query(`SELECT project, source_path, title, body FROM guardrails WHERE source_path = ?`, n.Path)
	if err == nil {
		for grows.Next() {
			var g Guardrail
			if grows.Scan(&g.Project, &g.SourcePath, &g.Title, &g.Body) == nil {
				det.Guardrails = append(det.Guardrails, g)
			}
		}
		grows.Close()
	}

	orows, err := s.db.Query(`
		SELECT DISTINCT t.id, t.name, t.title, t.project, t.path
		FROM edges e
		JOIN nodes t ON (t.id = e.dst_id OR t.name = e.dst_name COLLATE NOCASE OR t.title = e.dst_name COLLATE NOCASE)
		WHERE e.src_id = ? AND e.rel = 'wikilink' AND t.kind = 'note' AND t.id LIKE 'note:%' AND t.id != ?
		ORDER BY t.title COLLATE NOCASE ASC
		LIMIT 24
	`, n.ID, n.ID)
	if err == nil {
		for orows.Next() {
			var ti TreeItem
			if orows.Scan(&ti.ID, &ti.Name, &ti.Title, &ti.Project, &ti.Path) == nil {
				if r, err := filepath.Rel(absVault, ti.Path); err == nil {
					ti.RelPath = filepath.ToSlash(r)
				}
				det.Outlinks = append(det.Outlinks, ti)
			}
		}
		orows.Close()
	}

	brows, err := s.db.Query(`
		SELECT DISTINCT src.id, src.name, src.title, src.project, src.path
		FROM edges e
		JOIN nodes src ON src.id = e.src_id
		WHERE e.rel = 'wikilink'
		  AND src.kind = 'note' AND src.id LIKE 'note:%'
		  AND src.id != ?
		  AND (e.dst_id = ? OR e.dst_name = ? COLLATE NOCASE OR e.dst_name = ? COLLATE NOCASE)
		ORDER BY src.title COLLATE NOCASE ASC
		LIMIT 32
	`, n.ID, n.ID, n.Name, n.Title)
	if err == nil {
		for brows.Next() {
			var ti TreeItem
			if brows.Scan(&ti.ID, &ti.Name, &ti.Title, &ti.Project, &ti.Path) == nil {
				if r, err := filepath.Rel(absVault, ti.Path); err == nil {
					ti.RelPath = filepath.ToSlash(r)
				}
				det.Backlinks = append(det.Backlinks, ti)
			}
		}
		brows.Close()
	}

	crows, err := s.db.Query(`
		SELECT DISTINCT c.id, c.kind, c.name, c.project, c.path, c.line_start, c.line_end, c.summary, c.complexity, c.layer
		FROM edges e
		JOIN nodes c ON (c.id = e.dst_id OR c.name = e.dst_name COLLATE NOCASE)
		WHERE e.src_id = ? AND e.rel = 'documents_code' AND c.kind NOT IN ('note', 'concept')
		ORDER BY c.kind ASC, c.name ASC
		LIMIT 20
	`, n.ID)
	var rawCode []CodeHit
	if err == nil {
		for crows.Next() {
			var ch CodeHit
			if crows.Scan(&ch.ID, &ch.Kind, &ch.Name, &ch.Project, &ch.Path, &ch.LineStart, &ch.LineEnd, &ch.Summary, &ch.Complexity, &ch.Layer) == nil {
				rawCode = append(rawCode, ch)
			}
		}
		crows.Close()
	}
	for _, ch := range rawCode {
		ch.Callers = s.symbolCallers(ch.Name, ch.ID, 5)
		det.CodeSymbols = append(det.CodeSymbols, ch)
	}
	det.StaleRefs = s.NoteStaleCodeRefs(n.ID)

	return det, nil
}

func (s *Store) QuickSearch(vaultRoot, query, project string) (SearchResults, error) {
	res := SearchResults{Query: query}
	ftsQ := buildFTSQuery(query)
	if ftsQ == "" {
		return res, nil
	}
	absVault, _ := filepath.Abs(vaultRoot)

	noteSQL := `
		SELECT n.id, n.name, n.title, n.project, n.path, n.tags
		FROM nodes_fts f
		JOIN nodes n ON n.id = f.node_id
		WHERE nodes_fts MATCH ? AND n.kind = 'note' AND n.id LIKE 'note:%'
	`
	args := []any{ftsQ}
	if strings.TrimSpace(project) != "" {
		noteSQL += ` AND n.project LIKE ? COLLATE NOCASE`
		args = append(args, "%"+project+"%")
	}
	noteSQL += ` ORDER BY bm25(nodes_fts) LIMIT 15`

	nrows, err := s.db.Query(noteSQL, args...)
	if err == nil {
		for nrows.Next() {
			var ti TreeItem
			if nrows.Scan(&ti.ID, &ti.Name, &ti.Title, &ti.Project, &ti.Path, &ti.Tags) == nil {
				if r, rerr := filepath.Rel(absVault, ti.Path); rerr == nil {
					ti.RelPath = filepath.ToSlash(r)
					dir := filepath.ToSlash(filepath.Dir(r))
					if dir != "." {
						ti.Folder = dir
					}
				}
				res.Notes = append(res.Notes, ti)
			}
		}
		nrows.Close()
	}

	codeSQL := `
		SELECT n.id, n.kind, n.name, n.project, n.path, n.line_start, n.line_end, n.summary, n.complexity, n.layer
		FROM nodes_fts f
		JOIN nodes n ON n.id = f.node_id
		WHERE nodes_fts MATCH ? AND n.kind NOT IN ('note', 'concept')
	`
	cargs := []any{ftsQ}
	if strings.TrimSpace(project) != "" {
		codeSQL += ` AND n.project LIKE ? COLLATE NOCASE`
		cargs = append(cargs, "%"+project+"%")
	}
	codeSQL += ` ORDER BY bm25(nodes_fts) LIMIT 18`

	crows, err := s.db.Query(codeSQL, cargs...)
	if err == nil {
		for crows.Next() {
			var ch CodeHit
			if crows.Scan(&ch.ID, &ch.Kind, &ch.Name, &ch.Project, &ch.Path, &ch.LineStart, &ch.LineEnd, &ch.Summary, &ch.Complexity, &ch.Layer) == nil {
				res.CodeSymbols = append(res.CodeSymbols, ch)
			}
		}
		crows.Close()
	}
	return res, nil
}

func (s *Store) ListBlueprint(project string) ([]LayerRecord, []TourStep, error) {
	var layers []LayerRecord
	var tours []TourStep

	var lrows *sql.Rows
	var err error
	if strings.TrimSpace(project) != "" {
		lrows, err = s.db.Query(`SELECT id, project, name, description, node_ids FROM layers WHERE project LIKE ? COLLATE NOCASE ORDER BY id ASC`, "%"+project+"%")
	} else {
		lrows, err = s.db.Query(`SELECT id, project, name, description, node_ids FROM layers ORDER BY project ASC, id ASC`)
	}
	if err == nil {
		for lrows.Next() {
			var lr LayerRecord
			var raw string
			if lrows.Scan(&lr.ID, &lr.Project, &lr.Name, &lr.Description, &raw) == nil {
				_ = json.Unmarshal([]byte(raw), &lr.NodeIDs)
				layers = append(layers, lr)
			}
		}
		lrows.Close()
	}

	var trows *sql.Rows
	if strings.TrimSpace(project) != "" {
		trows, err = s.db.Query(`SELECT id, project, step_order, title, description, node_ids FROM tours WHERE project LIKE ? COLLATE NOCASE ORDER BY project ASC, step_order ASC`, "%"+project+"%")
	} else {
		trows, err = s.db.Query(`SELECT id, project, step_order, title, description, node_ids FROM tours ORDER BY project ASC, step_order ASC`)
	}
	if err == nil {
		for trows.Next() {
			var ts TourStep
			var raw string
			if trows.Scan(&ts.ID, &ts.Project, &ts.Order, &ts.Title, &ts.Description, &raw) == nil {
				_ = json.Unmarshal([]byte(raw), &ts.NodeIDs)
				tours = append(tours, ts)
			}
		}
		trows.Close()
	}
	return layers, tours, nil
}

func (s *Store) ProjectSummaries() ([]ProjectSummary, error) {
	pmap := map[string]*ProjectSummary{}
	ensure := func(name string) *ProjectSummary {
		if strings.TrimSpace(name) == "" {
			name = "root"
		}
		if p, ok := pmap[name]; ok {
			return p
		}
		p := &ProjectSummary{Name: name}
		pmap[name] = p
		return p
	}

	nrows, err := s.db.Query(`
		SELECT project,
		       SUM(CASE WHEN kind = 'note' AND id LIKE 'note:%' THEN 1 ELSE 0 END),
		       SUM(CASE WHEN kind NOT IN ('note', 'concept') THEN 1 ELSE 0 END)
		FROM nodes
		GROUP BY project
	`)
	if err != nil {
		return nil, err
	}
	for nrows.Next() {
		var proj string
		var notes, codes int
		if nrows.Scan(&proj, &notes, &codes) == nil {
			p := ensure(proj)
			p.Notes += notes
			p.CodeNodes += codes
		}
	}
	nrows.Close()

	grows, err := s.db.Query(`SELECT project, COUNT(*) FROM guardrails GROUP BY project`)
	if err == nil {
		for grows.Next() {
			var proj string
			var cnt int
			if grows.Scan(&proj, &cnt) == nil {
				ensure(proj).Guardrails += cnt
			}
		}
		grows.Close()
	}

	lrows, err := s.db.Query(`SELECT project, COUNT(*) FROM layers GROUP BY project`)
	if err == nil {
		for lrows.Next() {
			var proj string
			var cnt int
			if lrows.Scan(&proj, &cnt) == nil {
				ensure(proj).Layers += cnt
			}
		}
		lrows.Close()
	}

	wrows, err := s.db.Query(`
		SELECT n.project, COUNT(*)
		FROM edges e
		JOIN nodes n ON n.id = e.src_id
		WHERE e.rel IN ('documents_code', 'queries_table', 'calls_endpoint')
		GROUP BY n.project
	`)
	if err == nil {
		for wrows.Next() {
			var proj string
			var cnt int
			if wrows.Scan(&proj, &cnt) == nil {
				ensure(proj).WovenLinks += cnt
			}
		}
		wrows.Close()
	}

	out := make([]ProjectSummary, 0, len(pmap))
	for _, p := range pmap {
		if p.Notes == 0 && p.CodeNodes == 0 && p.Layers == 0 {
			continue
		}
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool {
		scoreI := out[i].Notes*4 + out[i].CodeNodes + out[i].WovenLinks*2 + out[i].Layers*10
		scoreJ := out[j].Notes*4 + out[j].CodeNodes + out[j].WovenLinks*2 + out[j].Layers*10
		if scoreI != scoreJ {
			return scoreI > scoreJ
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (s *Store) computeDegrees() map[string]int {
	deg := map[string]int{}
	rows, err := s.db.Query(`
		SELECT node_id, SUM(cnt) FROM (
			SELECT src_id AS node_id, COUNT(*) AS cnt FROM edges GROUP BY src_id
			UNION ALL
			SELECT dst_id AS node_id, COUNT(*) AS cnt FROM edges WHERE dst_id != '' GROUP BY dst_id
		) GROUP BY node_id
	`)
	if err == nil {
		for rows.Next() {
			var id string
			var cnt int
			if rows.Scan(&id, &cnt) == nil {
				deg[id] = cnt
			}
		}
		rows.Close()
	}
	return deg
}

func (s *Store) BuildOverview(vaultRoot string) (OverviewPayload, error) {
	stats, err := s.Stats()
	if err != nil {
		return OverviewPayload{}, err
	}
	projects, _ := s.ProjectSummaries()
	guards, _ := s.ListGuardrails("", 24)
	layers, tours, _ := s.ListBlueprint("")
	absVault, _ := filepath.Abs(vaultRoot)

	byRel := map[string]int{}
	rrows, err := s.db.Query(`SELECT rel, COUNT(*) FROM edges GROUP BY rel`)
	if err == nil {
		for rrows.Next() {
			var rel string
			var cnt int
			if rrows.Scan(&rel, &cnt) == nil {
				byRel[rel] = cnt
			}
		}
		rrows.Close()
	}

	deg := s.computeDegrees()
	var allNodes []GraphNode
	nrows, err := s.db.Query(`SELECT id, kind, name, title, project, path, line_start, summary, complexity, layer FROM nodes WHERE kind != 'concept'`)
	if err == nil {
		for nrows.Next() {
			var gn GraphNode
			if nrows.Scan(&gn.ID, &gn.Kind, &gn.Name, &gn.Title, &gn.Project, &gn.Path, &gn.LineStart, &gn.Summary, &gn.Complexity, &gn.Layer) == nil {
				gn.Degree = deg[gn.ID]
				if gn.Degree == 0 {
					continue
				}
				if gn.Kind == "note" {
					if rel, rerr := filepath.Rel(absVault, gn.Path); rerr == nil && !strings.HasPrefix(rel, "..") {
						gn.RelPath = filepath.ToSlash(rel)
					}
				}
				allNodes = append(allNodes, gn)
			}
		}
		nrows.Close()
	}
	sort.Slice(allNodes, func(i, j int) bool {
		if allNodes[i].Degree != allNodes[j].Degree {
			return allNodes[i].Degree > allNodes[j].Degree
		}
		return allNodes[i].Name < allNodes[j].Name
	})

	var topHubs []GraphNode
	noteHubs, codeHubs := 0, 0
	for _, gn := range allNodes {
		if gn.Kind == "note" && noteHubs < 5 {
			topHubs = append(topHubs, gn)
			noteHubs++
		} else if gn.Kind != "note" && codeHubs < 5 {
			topHubs = append(topHubs, gn)
			codeHubs++
		}
		if len(topHubs) >= 10 {
			break
		}
	}

	var recent []RecentFile
	frows, err := s.db.Query(`SELECT path, scope, indexed_at FROM files ORDER BY indexed_at DESC LIMIT 8`)
	if err == nil {
		for frows.Next() {
			var rf RecentFile
			if frows.Scan(&rf.Path, &rf.Scope, &rf.IndexedAt) == nil {
				rf.Name = filepath.Base(rf.Path)
				recent = append(recent, rf)
			}
		}
		frows.Close()
	}

	return OverviewPayload{
		Stats:       stats,
		ByRel:       byRel,
		Projects:    projects,
		Layers:      layers,
		Tours:       tours,
		TopHubs:     topHubs,
		Guardrails:  guards,
		RecentFiles: recent,
	}, nil
}

func (s *Store) loadCatalogAndEdges(absVault string) (map[string]GraphNode, []GraphEdge, error) {
	deg := s.computeDegrees()
	catalog := map[string]GraphNode{}
	byName := map[string]string{}

	nrows, err := s.db.Query(`SELECT id, kind, name, title, project, path, line_start, summary, complexity, layer FROM nodes WHERE kind != 'concept'`)
	if err != nil {
		return nil, nil, err
	}
	for nrows.Next() {
		var gn GraphNode
		if nrows.Scan(&gn.ID, &gn.Kind, &gn.Name, &gn.Title, &gn.Project, &gn.Path, &gn.LineStart, &gn.Summary, &gn.Complexity, &gn.Layer) == nil {
			gn.Degree = deg[gn.ID]
			if gn.Kind == "note" {
				if rel, rerr := filepath.Rel(absVault, gn.Path); rerr == nil && !strings.HasPrefix(rel, "..") {
					gn.RelPath = filepath.ToSlash(rel)
				}
			}
			catalog[gn.ID] = gn
			lowerName := strings.ToLower(gn.Name)
			if existing, ok := byName[lowerName]; !ok || (gn.Kind == "note" && catalog[existing].Kind != "note") {
				byName[lowerName] = gn.ID
			}
			if gn.Title != "" {
				lowerTitle := strings.ToLower(gn.Title)
				if _, ok := byName[lowerTitle]; !ok {
					byName[lowerTitle] = gn.ID
				}
			}
		}
	}
	nrows.Close()

	var allEdges []GraphEdge
	erows, err := s.db.Query(`SELECT src_id, dst_id, dst_name, rel, weight FROM edges`)
	if err == nil {
		for erows.Next() {
			var src, dstID, dstName, rel string
			var w float64
			if erows.Scan(&src, &dstID, &dstName, &rel, &w) == nil {
				if _, ok := catalog[src]; !ok {
					continue
				}
				target := dstID
				if target == "" || catalog[target].ID == "" {
					target = byName[strings.ToLower(dstName)]
				}
				if target == "" || target == src {
					continue
				}
				if _, ok := catalog[target]; !ok {
					continue
				}
				if w <= 0 {
					w = defaultEdgeWeight(rel)
				}
				allEdges = append(allEdges, GraphEdge{Source: src, Target: target, Rel: rel, Weight: w})
				if dstID == "" {
					g := catalog[target]
					g.Degree++
					catalog[target] = g
				}
			}
		}
		erows.Close()
	}

	return catalog, allEdges, nil
}

func (s *Store) BuildUnifiedGraph(vaultRoot, project, focus string, kinds []string, limit int) (GraphPayload, error) {
	if limit <= 0 {
		limit = 260
	}
	if limit > 500 {
		limit = 500
	}
	absVault, _ := filepath.Abs(vaultRoot)
	projects, _ := s.ProjectSummaries()
	layers, tours, _ := s.ListBlueprint(project)

	catalog, allEdges, err := s.loadCatalogAndEdges(absVault)
	if err != nil {
		return GraphPayload{}, err
	}

	kindAllow := map[string]bool{}
	for _, k := range kinds {
		k = strings.ToLower(strings.TrimSpace(k))
		if k != "" {
			kindAllow[k] = true
		}
	}
	allowedKind := func(k string) bool {
		if len(kindAllow) == 0 {
			return true
		}
		return kindAllow[strings.ToLower(k)]
	}

	projFilter := strings.TrimSpace(project)
	matchesProj := func(p string) bool {
		if projFilter == "" {
			return true
		}
		return strings.EqualFold(p, projFilter) || strings.Contains(strings.ToLower(p), strings.ToLower(projFilter))
	}

	selected := map[string]GraphNode{}
	focusTrim := strings.TrimSpace(focus)

	if focusTrim != "" {
		var frontier []string
		focusLower := strings.ToLower(focusTrim)

		// Support focusing an entire architectural layer (e.g. "layer:...")
		for _, lr := range layers {
			if strings.EqualFold(lr.ID, focusTrim) || strings.EqualFold(lr.Name, focusTrim) {
				for _, nid := range lr.NodeIDs {
					if gn, ok := catalog[nid]; ok && len(selected) < limit {
						gn.Hop = 0
						selected[gn.ID] = gn
						frontier = append(frontier, gn.ID)
					}
				}
			}
		}

		if len(frontier) == 0 {
			for _, gn := range catalog {
				if gn.ID == focusTrim || gn.ID == "note:"+strings.TrimPrefix(focusTrim, "/") ||
					strings.ToLower(gn.Name) == focusLower || strings.ToLower(gn.Title) == focusLower ||
					strings.EqualFold(gn.RelPath, focusTrim) {
					gn.Hop = 0
					selected[gn.ID] = gn
					frontier = append(frontier, gn.ID)
					break
				}
			}
		}

		adj := map[string][]string{}
		for _, e := range allEdges {
			adj[e.Source] = append(adj[e.Source], e.Target)
			adj[e.Target] = append(adj[e.Target], e.Source)
		}

		maxHops := 2
		if len(frontier) > 4 {
			maxHops = 1
		}
		for hop := 1; hop <= maxHops && len(frontier) > 0 && len(selected) < limit; hop++ {
			var next []string
			for _, cur := range frontier {
				for _, nbID := range adj[cur] {
					if _, exists := selected[nbID]; exists {
						continue
					}
					nb := catalog[nbID]
					if !allowedKind(nb.Kind) || !matchesProj(nb.Project) {
						continue
					}
					nb.Hop = hop
					selected[nbID] = nb
					next = append(next, nbID)
					if len(selected) >= limit {
						break
					}
				}
				if len(selected) >= limit {
					break
				}
			}
			frontier = next
		}
	} else {
		var notesList []GraphNode
		var codeList []GraphNode
		for _, gn := range catalog {
			if !matchesProj(gn.Project) || !allowedKind(gn.Kind) {
				continue
			}
			if gn.Kind == "note" {
				notesList = append(notesList, gn)
			} else {
				codeList = append(codeList, gn)
			}
		}
		sort.Slice(notesList, func(i, j int) bool { return notesList[i].Degree > notesList[j].Degree })
		sort.Slice(codeList, func(i, j int) bool { return codeList[i].Degree > codeList[j].Degree })

		noteCap := min(len(notesList), max(limit*3/5, min(len(notesList), 160)))
		for i := 0; i < noteCap && len(selected) < limit; i++ {
			n := notesList[i]
			n.Hop = 1
			selected[n.ID] = n
		}

		// Guarantee high-signal cross-domain bridges (Note->Code, Code->SQL Table, Frontend->Endpoint)
		for _, e := range allEdges {
			if len(selected) >= limit {
				break
			}
			if e.Rel == "documents_code" || e.Rel == "queries_table" || e.Rel == "calls_endpoint" || e.Rel == "provides_endpoint" {
				_, okS := selected[e.Source]
				_, okD := selected[e.Target]
				if okS && !okD {
					dst := catalog[e.Target]
					if allowedKind(dst.Kind) && matchesProj(dst.Project) {
						dst.Hop = 1
						selected[dst.ID] = dst
					}
				} else if okD && !okS {
					src := catalog[e.Source]
					if allowedKind(src.Kind) && matchesProj(src.Project) {
						src.Hop = 1
						selected[src.ID] = src
					}
				}
			}
		}

		for _, c := range codeList {
			if len(selected) >= limit {
				break
			}
			if c.Degree == 0 && len(selected) > 40 {
				continue
			}
			if _, exists := selected[c.ID]; !exists {
				c.Hop = 2
				selected[c.ID] = c
			}
		}
	}

	nodeCounts := map[string]int{}
	nodesOut := make([]GraphNode, 0, len(selected))
	for _, gn := range selected {
		nodeCounts[gn.Kind]++
		nodesOut = append(nodesOut, gn)
	}
	sort.Slice(nodesOut, func(i, j int) bool {
		if nodesOut[i].Hop != nodesOut[j].Hop {
			return nodesOut[i].Hop < nodesOut[j].Hop
		}
		if nodesOut[i].Degree != nodesOut[j].Degree {
			return nodesOut[i].Degree > nodesOut[j].Degree
		}
		return nodesOut[i].ID < nodesOut[j].ID
	})

	edgeCounts := map[string]int{}
	seenEdge := map[string]bool{}
	var edgesOut []GraphEdge
	for _, e := range allEdges {
		if _, okS := selected[e.Source]; !okS {
			continue
		}
		if _, okD := selected[e.Target]; !okD {
			continue
		}
		key := e.Source + "|" + e.Target + "|" + e.Rel
		if seenEdge[key] {
			continue
		}
		seenEdge[key] = true
		edgeCounts[e.Rel]++
		edgesOut = append(edgesOut, e)
	}

	return GraphPayload{
		Focus:      focusTrim,
		Project:    projFilter,
		Nodes:      nodesOut,
		Edges:      edgesOut,
		Projects:   projects,
		Layers:     layers,
		Tours:      tours,
		NodeCounts: nodeCounts,
		EdgeCounts: edgeCounts,
	}, nil
}

// FindNeuralPath discovers the shortest synaptic pathway between any two notes, functions, endpoints, or SQL tables.
func (s *Store) FindNeuralPath(vaultRoot, fromQuery, toQuery string) (PathResult, error) {
	res := PathResult{
		From:  fromQuery,
		To:    toQuery,
		Nodes: []GraphNode{},
		Edges: []GraphEdge{},
	}
	fq := strings.TrimSpace(fromQuery)
	tq := strings.TrimSpace(toQuery)
	if fq == "" || tq == "" {
		return res, fmt.Errorf("both from and to selectors are required")
	}

	absVault, _ := filepath.Abs(vaultRoot)
	catalog, allEdges, err := s.loadCatalogAndEdges(absVault)
	if err != nil {
		return res, err
	}

	matchNode := func(q string) string {
		ql := strings.ToLower(q)
		var subMatch string
		for _, gn := range catalog {
			if gn.ID == q || strings.ToLower(gn.Name) == ql || strings.ToLower(gn.Title) == ql || strings.EqualFold(gn.RelPath, q) {
				return gn.ID
			}
			if subMatch == "" && (strings.Contains(strings.ToLower(gn.Name), ql) || strings.Contains(strings.ToLower(gn.Title), ql)) {
				subMatch = gn.ID
			}
		}
		return subMatch
	}

	startID := matchNode(fq)
	endID := matchNode(tq)
	if startID == "" || endID == "" {
		return res, nil
	}
	if startID == endID {
		n := catalog[startID]
		n.Hop = 0
		res.Found = true
		res.Nodes = []GraphNode{n}
		return res, nil
	}

	type adjLink struct {
		peer string
		edge GraphEdge
	}
	adj := map[string][]adjLink{}
	for _, e := range allEdges {
		adj[e.Source] = append(adj[e.Source], adjLink{peer: e.Target, edge: e})
		adj[e.Target] = append(adj[e.Target], adjLink{peer: e.Source, edge: e})
	}

	visited := map[string]bool{startID: true}
	parentNode := map[string]string{}
	parentEdge := map[string]GraphEdge{}
	queue := []string{startID}
	found := false

	for len(queue) > 0 && !found {
		cur := queue[0]
		queue = queue[1:]
		for _, lk := range adj[cur] {
			if visited[lk.peer] {
				continue
			}
			visited[lk.peer] = true
			parentNode[lk.peer] = cur
			parentEdge[lk.peer] = lk.edge
			if lk.peer == endID {
				found = true
				break
			}
			queue = append(queue, lk.peer)
		}
	}

	if !found {
		return res, nil
	}

	var chainIDs []string
	for cur := endID; cur != ""; cur = parentNode[cur] {
		chainIDs = append(chainIDs, cur)
		if cur == startID {
			break
		}
	}
	// Reverse chainIDs from start -> end
	for i, j := 0, len(chainIDs)-1; i < j; i, j = i+1, j-1 {
		chainIDs[i], chainIDs[j] = chainIDs[j], chainIDs[i]
	}

	for hop, id := range chainIDs {
		gn := catalog[id]
		gn.Hop = hop
		res.Nodes = append(res.Nodes, gn)
		if hop > 0 {
			res.Edges = append(res.Edges, parentEdge[id])
		}
	}
	res.Found = true
	res.Hops = len(res.Edges)
	return res, nil
}

type DomainModule struct {
	Module    string `json:"module"`
	Files     int    `json:"files"`
	Symbols   int    `json:"symbols"`
	Endpoints int    `json:"endpoints,omitempty"`
}

type ProjectOnboardingDigest struct {
	Project     string         `json:"project"`
	TechStack   map[string]int `json:"tech_stack,omitempty"`
	Domains     []DomainModule `json:"domain_modules,omitempty"`
	Tables      []string       `json:"sql_tables,omitempty"`
	KeySpecs    []string       `json:"vault_specs,omitempty"`
	Guardrails  []Guardrail    `json:"guardrails,omitempty"`
	FileCount   int            `json:"file_count"`
	SymbolCount int            `json:"symbol_count"`
}

// BuildProjectOnboarding synthesizes a compact, deterministic onboarding & domain-module digest
// for a single project (tech stack, domain directories, SQL tables, vault specs, and guardrails).
func (s *Store) BuildProjectOnboarding(project string) (ProjectOnboardingDigest, error) {
	p := strings.TrimSpace(project)
	out := ProjectOnboardingDigest{
		Project:   p,
		TechStack: map[string]int{},
	}
	if p == "" {
		return out, nil
	}

	rows, err := s.db.Query(`
		SELECT kind, name, title, path
		FROM nodes
		WHERE project = ? COLLATE NOCASE AND kind != 'concept'
	`, p)
	if err != nil {
		return out, err
	}
	defer rows.Close()

	domainMap := map[string]*DomainModule{}
	tableSeen := map[string]bool{}
	specSeen := map[string]bool{}

	for rows.Next() {
		var kind, name, title, path string
		if rows.Scan(&kind, &name, &title, &path) != nil {
			continue
		}
		switch kind {
		case "note":
			if !specSeen[title] && len(out.KeySpecs) < 12 {
				specSeen[title] = true
				out.KeySpecs = append(out.KeySpecs, title)
			}
		case "table":
			if !tableSeen[name] && len(out.Tables) < 24 {
				tableSeen[name] = true
				out.Tables = append(out.Tables, name)
			}
		case "file":
			out.FileCount++
			ext := strings.ToLower(filepath.Ext(path))
			if ext != "" {
				out.TechStack[ext]++
			}
			mod := inferDomainModule(title)
			dm, ok := domainMap[mod]
			if !ok {
				dm = &DomainModule{Module: mod}
				domainMap[mod] = dm
			}
			dm.Files++
		case "endpoint":
			out.SymbolCount++
			mod := inferDomainModule(extractRelModulePath(path, p))
			dm, ok := domainMap[mod]
			if !ok {
				dm = &DomainModule{Module: mod}
				domainMap[mod] = dm
			}
			dm.Endpoints++
		default:
			out.SymbolCount++
			mod := inferDomainModule(extractRelModulePath(path, p))
			dm, ok := domainMap[mod]
			if !ok {
				dm = &DomainModule{Module: mod}
				domainMap[mod] = dm
			}
			dm.Symbols++
		}
	}

	sort.Strings(out.Tables)
	domains := make([]DomainModule, 0, len(domainMap))
	for _, dm := range domainMap {
		if dm.Files == 0 && dm.Symbols == 0 && dm.Endpoints == 0 {
			continue
		}
		domains = append(domains, *dm)
	}
	sort.Slice(domains, func(i, j int) bool {
		si := domains[i].Files*3 + domains[i].Symbols + domains[i].Endpoints*4
		sj := domains[j].Files*3 + domains[j].Symbols + domains[j].Endpoints*4
		if si != sj {
			return si > sj
		}
		return domains[i].Module < domains[j].Module
	})
	if len(domains) > 12 {
		domains = domains[:12]
	}
	out.Domains = domains
	out.Guardrails, _ = s.ListGuardrails(p, 6)
	return out, nil
}

func extractRelModulePath(absPath, project string) string {
	slash := filepath.ToSlash(absPath)
	needle := "/" + project + "/"
	if idx := strings.LastIndex(strings.ToLower(slash), strings.ToLower(needle)); idx >= 0 {
		return slash[idx+len(needle):]
	}
	return filepath.Base(absPath)
}

func inferDomainModule(relSlash string) string {
	parts := strings.Split(strings.TrimLeft(filepath.ToSlash(relSlash), "/"), "/")
	if len(parts) <= 1 {
		return "root"
	}
	// Group one level deeper under generic containers (src/, internal/, api/, web/, lib/, app/)
	first := strings.ToLower(parts[0])
	if (first == "src" || first == "internal" || first == "api" || first == "web" || first == "lib" || first == "app" || first == "backend" || first == "frontend") && len(parts) >= 3 {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}
