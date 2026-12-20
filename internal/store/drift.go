package store

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type DirtyFileItem struct {
	Project      string   `json:"project"`
	Status       string   `json:"status"`
	RelPath      string   `json:"rel_path"`
	AbsPath      string   `json:"abs_path"`
	NodeID       string   `json:"node_id,omitempty"`
	Symbols      []string `json:"symbols,omitempty"`
	RelatedTests []string `json:"related_tests,omitempty"`
}

type BrokenSynapse struct {
	NoteID    string `json:"note_id"`
	NoteTitle string `json:"note_title"`
	Project   string `json:"project"`
	Missing   string `json:"missing"`
	Line      int    `json:"line"`
}

type StaleMemoryItem struct {
	ID           int64  `json:"id"`
	Scope        string `json:"scope"`
	Kind         string `json:"kind,omitempty"`
	Title        string `json:"title"`
	Reason       string `json:"reason"`
	EvidencePath string `json:"evidence_path,omitempty"`
	UpdatedAt    string `json:"updated_at"`
}

type DriftReport struct {
	Project           string            `json:"project,omitempty"`
	DirtyFiles        []DirtyFileItem   `json:"dirty_files"`
	BrokenSynapses    []BrokenSynapse   `json:"broken_synapses"`
	UnguardedCritical []CodeHit         `json:"unguarded_critical"`
	StaleMemories     []StaleMemoryItem `json:"stale_memories,omitempty"`
	ActivatedIDs      []string          `json:"activated_ids"`
}

func (s *Store) ProjectNodesAndEdges(project string) ([]Node, []Edge, error) {
	nrows, err := s.db.Query(`
		SELECT id, kind, name, title, project, path, line_start, line_end, summary, complexity, layer
		FROM nodes
		WHERE project = ? COLLATE NOCASE AND kind != 'concept'
	`, project)
	if err != nil {
		return nil, nil, err
	}
	var nodes []Node
	nodeIDs := map[string]bool{}
	for nrows.Next() {
		var n Node
		if nrows.Scan(&n.ID, &n.Kind, &n.Name, &n.Title, &n.Project, &n.Path, &n.LineStart, &n.LineEnd, &n.Summary, &n.Complexity, &n.Layer) == nil {
			nodes = append(nodes, n)
			nodeIDs[n.ID] = true
		}
	}
	nrows.Close()

	erows, err := s.db.Query(`
		SELECT e.src_id, e.dst_name, e.dst_id, e.rel, e.path, e.line, e.weight
		FROM edges e
		JOIN nodes n ON n.id = e.src_id
		WHERE n.project = ? COLLATE NOCASE
	`, project)
	if err != nil {
		return nodes, nil, nil
	}
	var edges []Edge
	for erows.Next() {
		var e Edge
		if erows.Scan(&e.SrcID, &e.DstName, &e.DstID, &e.Rel, &e.Path, &e.Line, &e.Weight) == nil {
			edges = append(edges, e)
		}
	}
	erows.Close()
	return nodes, edges, nil
}

func (s *Store) AssignNodeLayers(layerMap map[string]string) error {
	if len(layerMap) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`UPDATE nodes SET layer = ? WHERE id = ? AND layer = ''`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for id, layer := range layerMap {
		_, _ = stmt.Exec(layer, id)
	}
	return tx.Commit()
}

func isLikelySourcePathRef(tok string) bool {
	trimmed := strings.TrimSpace(tok)
	lower := strings.ToLower(trimmed)
	if lower == "" || strings.HasPrefix(lower, "http") || strings.HasPrefix(lower, "--") || strings.ContainsAny(lower, " *?<>|") {
		return false
	}
	base := filepath.Base(lower)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if strings.HasPrefix(base, ".") || len(stem) < 2 {
		return false
	}
	switch stem {
	case "example", "sample", "foo", "bar", "your_file", "filename":
		return false
	}
	for _, validExt := range []string{
		".go", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".astro", ".vue", ".svelte",
		".py", ".sql", ".dart", ".prisma", ".php", ".rs", ".swift", ".kt", ".java",
		".rb", ".cs", ".c", ".h", ".cpp", ".cc", ".hpp", ".tf",
	} {
		if ext == validExt {
			return true
		}
	}
	// Non-code assets/configs (.css, .png, .json, .md, .env, .sh, etc.) are intentionally not AST-indexed
	// and must not trigger broken_synapses false positives just because they live under app/ or src/.
	if ext != "" {
		return false
	}
	for _, seg := range []string{"internal/", "cmd/", "src/", "pkg/", "app/", "migrations/"} {
		if strings.HasPrefix(lower, seg) || strings.Contains(lower, "/"+seg) {
			return true
		}
	}
	return false
}

func (s *Store) NoteStaleCodeRefs(noteID string) []string {
	rows, err := s.db.Query(`
		SELECT DISTINCT dst_name
		FROM edges
		WHERE src_id = ? AND rel = 'documents_code' AND dst_id = ''
		ORDER BY dst_name ASC
		LIMIT 16
	`, noteID)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var stale []string
	for rows.Next() {
		var name string
		if rows.Scan(&name) == nil && isLikelySourcePathRef(name) {
			stale = append(stale, name)
		}
	}
	return stale
}

func (s *Store) ComputeDriftReport(repos []string, project string) (DriftReport, error) {
	rep := DriftReport{
		Project:           strings.TrimSpace(project),
		DirtyFiles:        []DirtyFileItem{},
		BrokenSynapses:    []BrokenSynapse{},
		UnguardedCritical: []CodeHit{},
		ActivatedIDs:      []string{},
	}
	actSet := map[string]bool{}
	addAct := func(id string) {
		if id != "" && !actSet[id] {
			actSet[id] = true
			rep.ActivatedIDs = append(rep.ActivatedIDs, id)
		}
	}

	projFilter := strings.ToLower(strings.TrimSpace(project))
	matchesProj := func(p string) bool {
		if projFilter == "" {
			return true
		}
		return strings.ToLower(strings.TrimSpace(p)) == projFilter
	}

	// 1. Live Git Working-Tree Diff & Blast Lookup
	for _, repo := range repos {
		absRepo, err := filepath.Abs(repo)
		if err != nil {
			continue
		}
		repoName := filepath.Base(absRepo)
		if !matchesProj(repoName) {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		out, gerr := exec.CommandContext(ctx, "git", "-C", absRepo, "status", "--porcelain=v1").Output()
		cancel()
		if gerr != nil || len(out) == 0 {
			continue
		}

		for _, rawLine := range strings.Split(string(out), "\n") {
			if len(rawLine) < 4 {
				continue
			}
			status := strings.TrimSpace(rawLine[:2])
			rel := strings.TrimSpace(rawLine[3:])
			if idx := strings.Index(rel, " -> "); idx >= 0 {
				rel = strings.TrimSpace(rel[idx+4:])
			}
			rel = strings.Trim(rel, `"`)
			if rel == "" || strings.HasPrefix(rel, ".axoloom") || strings.HasPrefix(rel, ".obsidian") {
				continue
			}
			absFile := filepath.Join(absRepo, filepath.FromSlash(rel))
			item := DirtyFileItem{
				Project: repoName,
				Status:  status,
				RelPath: rel,
				AbsPath: absFile,
			}

			nrows, qerr := s.db.Query(`SELECT id, kind, name FROM nodes WHERE path = ? LIMIT 12`, absFile)
			if qerr == nil {
				for nrows.Next() {
					var nid, nkind, nname string
					if nrows.Scan(&nid, &nkind, &nname) == nil {
						addAct(nid)
						if nkind == "file" && item.NodeID == "" {
							item.NodeID = nid
						} else if nkind != "file" && len(item.Symbols) < 6 {
							item.Symbols = append(item.Symbols, nname)
						}
					}
				}
				nrows.Close()
			}

			dir := filepath.Dir(absFile)
			trows, terr := s.db.Query(`SELECT DISTINCT path FROM nodes WHERE kind = 'file' AND path LIKE ? AND (path LIKE '%_test.go' OR path LIKE '%.test.%' OR path LIKE '%.spec.%') LIMIT 4`, dir+"%")
			if terr == nil {
				for trows.Next() {
					var tp string
					if trows.Scan(&tp) == nil {
						item.RelatedTests = append(item.RelatedTests, filepath.Base(tp))
					}
				}
				trows.Close()
			}

			rep.DirtyFiles = append(rep.DirtyFiles, item)
			if len(rep.DirtyFiles) >= 32 {
				break
			}
		}
	}

	// 2. Spec-to-Code Broken Synapses (Markdown notes citing missing repository source files)
	knownRepoProjects := map[string]bool{}
	for _, repo := range repos {
		if absRepo, rerr := filepath.Abs(repo); rerr == nil {
			knownRepoProjects[strings.ToLower(filepath.Base(absRepo))] = true
		}
	}

	bSQL := `
		SELECT n.id, n.title, n.project, e.dst_name, e.line
		FROM edges e
		JOIN nodes n ON n.id = e.src_id
		WHERE e.rel = 'documents_code' AND e.dst_id = '' AND n.kind = 'note' AND n.id LIKE 'note:%'
	`
	var bArgs []any
	if projFilter != "" {
		bSQL += ` AND LOWER(TRIM(n.project)) = LOWER(?)`
		bArgs = append(bArgs, projFilter)
	}
	bSQL += ` ORDER BY n.project ASC, e.line ASC LIMIT 120`

	brows, err := s.db.Query(bSQL, bArgs...)
	if err == nil {
		seenBroken := map[string]bool{}
		for brows.Next() {
			var bs BrokenSynapse
			if brows.Scan(&bs.NoteID, &bs.NoteTitle, &bs.Project, &bs.Missing, &bs.Line) == nil {
				if !isLikelySourcePathRef(bs.Missing) {
					continue
				}
				// Require either a note scoped to an indexed repository or a canonical source-tree prefix
				// so general skill/reference notes mentioning scripts/... or bare filenames do not create false positives.
				lowerMissing := strings.ToLower(strings.TrimSpace(bs.Missing))
				hasCanonicalPrefix := false
				for _, pfx := range []string{"internal/", "cmd/", "src/", "pkg/", "app/", "migrations/", "lib/"} {
					if strings.HasPrefix(lowerMissing, pfx) {
						hasCanonicalPrefix = true
						break
					}
				}
				isIndexedRepoScope := knownRepoProjects[strings.ToLower(strings.TrimSpace(bs.Project))]
				if !hasCanonicalPrefix && !isIndexedRepoScope {
					continue
				}
				key := bs.NoteID + "|" + bs.Missing
				if seenBroken[key] {
					continue
				}
				seenBroken[key] = true
				addAct(bs.NoteID)
				rep.BrokenSynapses = append(rep.BrokenSynapses, bs)
				if len(rep.BrokenSynapses) >= 24 {
					break
				}
			}
		}
		brows.Close()
	}

	// 3. High-Impact Persistence / Endpoint Functions Without Adjacent Verification Tests
	testedDirs := map[string]bool{}
	tdRows, err := s.db.Query(`
		SELECT DISTINCT path FROM nodes
		WHERE kind = 'file' AND (path LIKE '%_test.go' OR path LIKE '%.test.%' OR path LIKE '%.spec.%' OR path LIKE '%_test.dart')
	`)
	if err == nil {
		for tdRows.Next() {
			var tp string
			if tdRows.Scan(&tp) == nil {
				testedDirs[filepath.Dir(tp)] = true
			}
		}
		tdRows.Close()
	}

	uSQL := `
		SELECT DISTINCT n.id, n.kind, n.name, n.project, n.path, n.line_start, n.line_end, n.summary, n.complexity, n.layer
		FROM edges e
		JOIN nodes n ON n.id = e.src_id
		WHERE e.rel IN ('queries_table', 'provides_endpoint')
		  AND n.kind = 'function'
		  AND NOT (n.id LIKE 'ua:%')
	`
	var uArgs []any
	if projFilter != "" {
		uSQL += ` AND LOWER(TRIM(n.project)) = LOWER(?)`
		uArgs = append(uArgs, projFilter)
	}
	uSQL += ` LIMIT 80`

	urows, err := s.db.Query(uSQL, uArgs...)
	if err == nil {
		for urows.Next() {
			var ch CodeHit
			if urows.Scan(&ch.ID, &ch.Kind, &ch.Name, &ch.Project, &ch.Path, &ch.LineStart, &ch.LineEnd, &ch.Summary, &ch.Complexity, &ch.Layer) == nil {
				if testedDirs[filepath.Dir(ch.Path)] {
					continue
				}
				addAct(ch.ID)
				rep.UnguardedCritical = append(rep.UnguardedCritical, ch)
				if len(rep.UnguardedCritical) >= 16 {
					break
				}
			}
		}
		urows.Close()
	}

	// 4. Stale-Memory Radar (evidence modified in Git, or non-builtin memory unused >60 days)
	if dirs, derr := s.ListDirectives(project); derr == nil && len(dirs) > 0 {
		cutoff := time.Now().UTC().AddDate(0, 0, -60)
		dirtyNorm := make([]string, 0, len(rep.DirtyFiles))
		for _, df := range rep.DirtyFiles {
			dirtyNorm = append(dirtyNorm, filepath.ToSlash(df.RelPath))
		}
		for _, d := range dirs {
			flagged := false
			if strings.TrimSpace(d.EvidencePaths) != "" && len(dirtyNorm) > 0 {
				for _, rawEv := range strings.Split(d.EvidencePaths, ",") {
					ev := strings.TrimSpace(filepath.ToSlash(rawEv))
					if ev == "" {
						continue
					}
					for _, dp := range dirtyNorm {
						if dp == ev || strings.HasSuffix(dp, "/"+ev) || strings.HasSuffix(ev, "/"+dp) {
							rep.StaleMemories = append(rep.StaleMemories, StaleMemoryItem{
								ID:           d.ID,
								Scope:        d.Scope,
								Kind:         d.Kind,
								Title:        d.Title,
								Reason:       "evidence_modified_in_git",
								EvidencePath: ev,
								UpdatedAt:    d.UpdatedAt,
							})
							flagged = true
							break
						}
					}
					if flagged {
						break
					}
				}
			}
			if !flagged && d.Source != "builtin" && d.HitCount == 0 {
				tsRaw := d.ValidFrom
				if tsRaw == "" {
					tsRaw = d.UpdatedAt
				}
				if ts, perr := time.Parse(time.RFC3339, tsRaw); perr == nil && ts.Before(cutoff) {
					rep.StaleMemories = append(rep.StaleMemories, StaleMemoryItem{
						ID:        d.ID,
						Scope:     d.Scope,
						Kind:      d.Kind,
						Title:     d.Title,
						Reason:    "unused_over_60d",
						UpdatedAt: d.UpdatedAt,
					})
				}
			}
			if len(rep.StaleMemories) >= 16 {
				break
			}
		}
	}

	return rep, nil
}

func (s *Store) BuildDriftGraph(vaultRoot string, repos []string, project string, limit int) (GraphPayload, DriftReport, error) {
	if limit <= 0 {
		limit = 220
	}
	drift, err := s.ComputeDriftReport(repos, project)
	if err != nil {
		return GraphPayload{}, drift, err
	}
	if len(drift.ActivatedIDs) == 0 {
		gp, gerr := s.BuildUnifiedGraph(vaultRoot, project, "", nil, limit)
		return gp, drift, gerr
	}

	absVault, _ := filepath.Abs(vaultRoot)
	projects, _ := s.ProjectSummaries()
	layers, tours, _ := s.ListBlueprint(project)
	catalog, allEdges, cerr := s.loadCatalogAndEdges(absVault)
	if cerr != nil {
		return GraphPayload{}, drift, cerr
	}

	selected := map[string]GraphNode{}
	var frontier []string
	for _, id := range drift.ActivatedIDs {
		if gn, ok := catalog[id]; ok && len(selected) < limit {
			gn.Hop = 0
			selected[id] = gn
			frontier = append(frontier, id)
		}
	}

	adj := map[string][]string{}
	for _, e := range allEdges {
		adj[e.Source] = append(adj[e.Source], e.Target)
		adj[e.Target] = append(adj[e.Target], e.Source)
	}
	for _, cur := range frontier {
		for _, nbID := range adj[cur] {
			if len(selected) >= limit {
				break
			}
			if _, exists := selected[nbID]; !exists {
				nb := catalog[nbID]
				nb.Hop = 1
				selected[nbID] = nb
			}
		}
	}

	nodeCounts := map[string]int{}
	nodesOut := make([]GraphNode, 0, len(selected))
	for _, gn := range selected {
		nodeCounts[gn.Kind]++
		nodesOut = append(nodesOut, gn)
	}
	edgeCounts := map[string]int{}
	var edgesOut []GraphEdge
	seenEdge := map[string]bool{}
	for _, e := range allEdges {
		if _, okS := selected[e.Source]; !okS {
			continue
		}
		if _, okD := selected[e.Target]; !okD {
			continue
		}
		key := e.Source + "|" + e.Target + "|" + e.Rel
		if !seenEdge[key] {
			seenEdge[key] = true
			edgeCounts[e.Rel]++
			edgesOut = append(edgesOut, e)
		}
	}

	return GraphPayload{
		Focus:      "__drift__",
		Project:    project,
		Nodes:      nodesOut,
		Edges:      edgesOut,
		Projects:   projects,
		Layers:     layers,
		Tours:      tours,
		NodeCounts: nodeCounts,
		EdgeCounts: edgeCounts,
	}, drift, nil
}
