package store

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

type ImportCycle struct {
	Project string   `json:"project"`
	Files   []string `json:"files"`
}

type AffectedTest struct {
	Project string `json:"project"`
	Path    string `json:"path"`
	Hops    int    `json:"hops"`
	Via     string `json:"via"`
}

type AffectedTestsReport struct {
	Project      string         `json:"project,omitempty"`
	ChangedFiles []string       `json:"changed_files"`
	Tests        []AffectedTest `json:"affected_tests"`
}

// FindImportCycles detects circular import chains among resolved file->file import edges.
func (s *Store) FindImportCycles(project string) ([]ImportCycle, error) {
	p := strings.TrimSpace(project)
	q := `
		SELECT src.id, src.project, src.title, dst.id, dst.title
		FROM edges e
		JOIN nodes src ON src.id = e.src_id
		JOIN nodes dst ON dst.id = e.dst_id
		WHERE e.rel = 'imports' AND e.dst_id != '' AND src.kind = 'file' AND dst.kind = 'file'
	`
	var args []any
	if p != "" {
		q += ` AND src.project = ? COLLATE NOCASE AND dst.project = ? COLLATE NOCASE`
		args = append(args, p, p)
	}
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	adj := map[string][]string{}
	label := map[string]string{}
	projOf := map[string]string{}
	nodeSet := map[string]bool{}

	for rows.Next() {
		var sid, sproj, stitle, did, dtitle string
		if rows.Scan(&sid, &sproj, &stitle, &did, &dtitle) != nil {
			continue
		}
		if sid == did {
			continue
		}
		adj[sid] = append(adj[sid], did)
		label[sid] = stitle
		label[did] = dtitle
		projOf[sid] = sproj
		projOf[did] = sproj
		nodeSet[sid] = true
		nodeSet[did] = true
	}

	nodes := make([]string, 0, len(nodeSet))
	for id := range nodeSet {
		sort.Strings(adj[id])
		nodes = append(nodes, id)
	}
	sort.Strings(nodes)

	const (
		unvisited = 0
		visiting  = 1
		done      = 2
	)
	state := map[string]int{}
	stack := []string{}
	stackPos := map[string]int{}
	seenCanon := map[string]bool{}
	var cycles []ImportCycle

	var dfs func(u string)
	dfs = func(u string) {
		if len(cycles) >= 32 {
			return
		}
		state[u] = visiting
		stackPos[u] = len(stack)
		stack = append(stack, u)

		for _, v := range adj[u] {
			if len(cycles) >= 32 {
				break
			}
			if state[v] == unvisited {
				dfs(v)
			} else if state[v] == visiting {
				pos := stackPos[v]
				rawCycle := append([]string{}, stack[pos:]...)
				if len(rawCycle) < 2 {
					continue
				}
				// Canonicalize cycle rotation starting at lexicographically smallest node ID
				minIdx := 0
				for i := 1; i < len(rawCycle); i++ {
					if rawCycle[i] < rawCycle[minIdx] {
						minIdx = i
					}
				}
				rot := append(append([]string{}, rawCycle[minIdx:]...), rawCycle[:minIdx]...)
				key := strings.Join(rot, "->")
				if !seenCanon[key] {
					seenCanon[key] = true
					files := make([]string, 0, len(rot)+1)
					for _, cid := range rot {
						files = append(files, label[cid])
					}
					files = append(files, label[rot[0]])
					cycles = append(cycles, ImportCycle{
						Project: projOf[rot[0]],
						Files:   files,
					})
				}
			}
		}

		stack = stack[:len(stack)-1]
		delete(stackPos, u)
		state[u] = done
	}

	for _, id := range nodes {
		if state[id] == unvisited {
			dfs(id)
		}
	}
	return cycles, nil
}

// FindAffectedTests performs a bounded reverse-graph BFS (depth <= 4) from changed files
// across imports, calls, endpoints, and SQL table queries to discover all impacted test files.
func (s *Store) FindAffectedTests(project string, changedPaths []string) (AffectedTestsReport, error) {
	rep := AffectedTestsReport{
		Project:      strings.TrimSpace(project),
		ChangedFiles: changedPaths,
	}
	if len(changedPaths) == 0 {
		return rep, nil
	}

	type nodeMeta struct {
		id      string
		name    string
		project string
		path    string
		kind    string
	}
	seeds := map[string]nodeMeta{}
	testMap := map[string]AffectedTest{}

	for _, rawP := range changedPaths {
		cp := strings.TrimSpace(filepath.ToSlash(rawP))
		if cp == "" {
			continue
		}
		q := `SELECT id, name, project, path, kind FROM nodes WHERE (path LIKE '%' || ? OR title = ?)`
		args := []any{cp, cp}
		if rep.Project != "" {
			q += ` AND project = ? COLLATE NOCASE`
			args = append(args, rep.Project)
		}
		rows, err := s.db.Query(q, args...)
		if err != nil {
			continue
		}
		for rows.Next() {
			var nm nodeMeta
			if rows.Scan(&nm.id, &nm.name, &nm.project, &nm.path, &nm.kind) == nil {
				seeds[nm.id] = nm
				if isTestPath(nm.path) {
					if _, ok := testMap[nm.path]; !ok {
						testMap[nm.path] = AffectedTest{
							Project: nm.project,
							Path:    nm.path,
							Hops:    0,
							Via:     "changed directly",
						}
					}
				}
			}
		}
		rows.Close()
	}

	// Also match sibling unit tests by naming convention (e.g. foo.go -> foo_test.go, foo.ts -> foo.test.ts)
	for _, nm := range seeds {
		if nm.kind != "file" || isTestPath(nm.path) {
			continue
		}
		ext := filepath.Ext(nm.path)
		stem := strings.TrimSuffix(filepath.Base(nm.path), ext)
		dir := filepath.Dir(nm.path)
		cands := []string{
			filepath.Join(dir, stem+"_test"+ext),
			filepath.Join(dir, stem+".test"+ext),
			filepath.Join(dir, stem+".spec"+ext),
			filepath.Join(dir, "test_"+stem+ext),
		}
		for _, cand := range cands {
			var tproj, tpath string
			if s.db.QueryRow(`SELECT project, path FROM nodes WHERE kind = 'file' AND path = ? LIMIT 1`, cand).Scan(&tproj, &tpath) == nil {
				if _, ok := testMap[tpath]; !ok {
					testMap[tpath] = AffectedTest{
						Project: tproj,
						Path:    tpath,
						Hops:    1,
						Via:     "sibling test of " + filepath.Base(nm.path),
					}
				}
			}
		}
	}

	// Reverse BFS up to 4 hops over resolved incoming edges
	type queueItem struct {
		id   string
		name string
		hop  int
	}
	visited := map[string]bool{}
	var queue []queueItem
	for _, nm := range seeds {
		visited[nm.id] = true
		queue = append(queue, queueItem{id: nm.id, name: nm.name, hop: 0})
	}

	for len(queue) > 0 && len(visited) < 400 {
		cur := queue[0]
		queue = queue[1:]
		if cur.hop >= 4 {
			continue
		}
		rows, err := s.db.Query(`
			SELECT n.id, n.name, n.project, n.path, e.rel
			FROM edges e
			JOIN nodes n ON n.id = e.src_id
			WHERE e.dst_id = ? AND e.rel IN ('imports', 'calls', 'provides_endpoint', 'calls_endpoint', 'queries_table')
			LIMIT 40
		`, cur.id)
		if err != nil {
			continue
		}
		for rows.Next() {
			var sid, sname, sproj, spath, rel string
			if rows.Scan(&sid, &sname, &sproj, &spath, &rel) != nil {
				continue
			}
			if rep.Project != "" && !strings.EqualFold(sproj, rep.Project) {
				continue
			}
			if isTestPath(spath) {
				if existing, ok := testMap[spath]; !ok || cur.hop+1 < existing.Hops {
					testMap[spath] = AffectedTest{
						Project: sproj,
						Path:    spath,
						Hops:    cur.hop + 1,
						Via:     fmt.Sprintf("%s %s", rel, cur.name),
					}
				}
			}
			if !visited[sid] {
				visited[sid] = true
				queue = append(queue, queueItem{id: sid, name: sname, hop: cur.hop + 1})
			}
		}
		rows.Close()
	}

	tests := make([]AffectedTest, 0, len(testMap))
	for _, t := range testMap {
		tests = append(tests, t)
	}
	sort.Slice(tests, func(i, j int) bool {
		if tests[i].Hops != tests[j].Hops {
			return tests[i].Hops < tests[j].Hops
		}
		return tests[i].Path < tests[j].Path
	})
	rep.Tests = tests
	return rep, nil
}
