package indexer

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/r17v/axoloom/internal/store"
)

// SynthesizeProjectBlueprint natively builds a 5-Layer Cortical Blueprint and automated
// Entrypoint-to-Persistence Synaptic Walkthroughs for any indexed repository without
// requiring any external pre-computed graph artifacts.
func SynthesizeProjectBlueprint(st *store.Store, project, repoRoot string) error {
	project = strings.TrimSpace(project)
	if project == "" {
		return nil
	}

	nodes, edges, err := st.ProjectNodesAndEdges(project)
	if err != nil || len(nodes) == 0 {
		return err
	}

	type bucketSpec struct {
		key  string
		name string
		desc string
		ids  []string
	}
	buckets := []*bucketSpec{
		{key: "l1", name: "L1: Intent & Guardrails", desc: "Architecture notes, permanent guardrails, and business rules governing this scope."},
		{key: "l2", name: "L2: Entry Surface", desc: "HTTP API endpoints, CLI commands, webhooks, and UI route handlers."},
		{key: "l3", name: "L3: Core Logic", desc: "Domain functions, services, types, and state orchestration."},
		{key: "l4", name: "L4: Data & Persistence", desc: "SQL tables, schemas, store queries, and repository persistence."},
		{key: "l5", name: "L5: Verification", desc: "Automated unit, integration, and security guard tests."},
	}

	queriesTableSrc := map[string]bool{}
	providesEndpointSrc := map[string]bool{}
	outAdj := map[string][]store.Edge{}
	inProviders := map[string][]string{}
	nodeMap := map[string]store.Node{}

	for _, n := range nodes {
		nodeMap[n.ID] = n
	}
	for _, e := range edges {
		outAdj[e.SrcID] = append(outAdj[e.SrcID], e)
		if e.Rel == "queries_table" {
			queriesTableSrc[e.SrcID] = true
		}
		if e.Rel == "provides_endpoint" {
			providesEndpointSrc[e.SrcID] = true
			if e.DstID != "" {
				inProviders[e.DstID] = append(inProviders[e.DstID], e.SrcID)
			}
		}
	}

	layerAssign := map[string]string{}
	for _, n := range nodes {
		if strings.HasPrefix(n.ID, "ua:") || n.Kind == "concept" {
			continue
		}
		idx := classifyCorticalTier(n, queriesTableSrc[n.ID], providesEndpointSrc[n.ID])
		b := buckets[idx]
		if len(b.ids) < 120 {
			b.ids = append(b.ids, n.ID)
		}
		if n.Layer == "" {
			layerAssign[n.ID] = b.name
		}
	}

	if len(layerAssign) > 0 {
		_ = st.AssignNodeLayers(layerAssign)
	}

	var layerRecs []store.LayerRecord
	for idx, b := range buckets {
		if len(b.ids) == 0 {
			continue
		}
		layerRecs = append(layerRecs, store.LayerRecord{
			ID:          fmt.Sprintf("syn:layer:%s:%d", project, idx+1),
			Project:     project,
			Name:        b.name,
			Description: b.desc,
			NodeIDs:     b.ids,
		})
	}

	// Build deterministic Entrypoint -> Handler -> SQL Table / Test walkthrough steps
	var tourRecs []store.TourStep
	stepOrder := 1

	// Step 1: Intent & Guardrails overview if notes exist
	if len(buckets[0].ids) > 0 {
		ids := buckets[0].ids
		if len(ids) > 8 {
			ids = ids[:8]
		}
		tourRecs = append(tourRecs, store.TourStep{
			ID:          fmt.Sprintf("syn:tour:%s:%d", project, stepOrder),
			Project:     project,
			Order:       stepOrder,
			Title:       "Intent, Specs & Guardrails",
			Description: fmt.Sprintf("%d specification notes governing %s before code execution.", len(buckets[0].ids), project),
			NodeIDs:     ids,
		})
		stepOrder++
	}

	// Step 2+: Trace up to 4 real execution flows from Endpoints (via their providing handlers)
	// and high-connectivity L2/L3 entry functions down to domain services and SQL tables.
	var entrySeeds []store.Node
	for _, n := range nodes {
		if strings.HasPrefix(n.ID, "ua:") {
			continue
		}
		if n.Kind == "endpoint" {
			entrySeeds = append(entrySeeds, n)
		}
	}

	maxFlows := 4
	flowsAdded := 0
	seenLead := map[string]bool{}
	addFlow := func(leadName string, chain []string) {
		if len(chain) < 2 || seenLead[leadName] || flowsAdded >= maxFlows {
			return
		}
		seenLead[leadName] = true
		names := make([]string, 0, len(chain))
		for _, cid := range chain {
			if cn, ok := nodeMap[cid]; ok {
				names = append(names, cn.Name)
			}
		}
		if len(names) < 2 {
			return
		}
		tourRecs = append(tourRecs, store.TourStep{
			ID:          fmt.Sprintf("syn:tour:%s:%d", project, stepOrder),
			Project:     project,
			Order:       stepOrder,
			Title:       fmt.Sprintf("Flow: %s", leadName),
			Description: strings.Join(names, " -> "),
			NodeIDs:     chain,
		})
		stepOrder++
		flowsAdded++
	}

	// Pass A: Endpoint -> Providing Function -> Callees / SQL Tables
	for _, seed := range entrySeeds {
		if flowsAdded >= maxFlows {
			break
		}
		chain := traceExecutionChain(seed.ID, nodeMap, outAdj, 6)
		if len(chain) < 2 {
			for _, provID := range inProviders[seed.ID] {
				prov, ok := nodeMap[provID]
				if !ok || prov.Kind == "file" || isTestFileOrSymbol(strings.ToLower(filepath.ToSlash(prov.Path)), strings.ToLower(prov.Name)) {
					continue
				}
				sub := traceExecutionChain(provID, nodeMap, outAdj, 5)
				if len(sub) >= 2 {
					chain = append([]string{seed.ID}, sub...)
					break
				}
			}
		}
		if len(chain) >= 3 {
			addFlow(seed.Name, chain)
		}
	}

	// Pass B: Top entry handlers & orchestrator functions (L2 then L3) sorted by outgoing call/SQL degree
	if flowsAdded < maxFlows {
		type fnCandidate struct {
			node store.Node
			deg  int
		}
		var cands []fnCandidate
		for _, tierIdx := range []int{1, 2} {
			for _, id := range buckets[tierIdx].ids {
				n, ok := nodeMap[id]
				if !ok || n.Kind != "function" {
					continue
				}
				deg := 0
				for _, e := range outAdj[id] {
					if e.DstID != "" && (e.Rel == "calls" || e.Rel == "queries_table" || e.Rel == "calls_endpoint") {
						if _, ok := nodeMap[e.DstID]; ok {
							deg++
						}
					}
				}
				if deg > 0 {
					cands = append(cands, fnCandidate{node: n, deg: deg})
				}
			}
		}
		// Simple deterministic selection of highest-degree functions first
		for i := 0; i < len(cands); i++ {
			best := i
			for j := i + 1; j < len(cands); j++ {
				if cands[j].deg > cands[best].deg {
					best = j
				}
			}
			cands[i], cands[best] = cands[best], cands[i]
		}
		for _, c := range cands {
			if flowsAdded >= maxFlows {
				break
			}
			chain := traceExecutionChain(c.node.ID, nodeMap, outAdj, 6)
			if len(chain) >= 3 {
				addFlow(c.node.Name, chain)
			}
		}
	}

	// Final Step: Verification & Persistence Layer summary
	if len(buckets[3].ids) > 0 || len(buckets[4].ids) > 0 {
		var combined []string
		for _, id := range buckets[3].ids {
			if len(combined) < 6 {
				combined = append(combined, id)
			}
		}
		for _, id := range buckets[4].ids {
			if len(combined) < 12 {
				combined = append(combined, id)
			}
		}
		tourRecs = append(tourRecs, store.TourStep{
			ID:          fmt.Sprintf("syn:tour:%s:%d", project, stepOrder),
			Project:     project,
			Order:       stepOrder,
			Title:       "Persistence & Verification Gate",
			Description: fmt.Sprintf("%d data/table nodes and %d automated test nodes.", len(buckets[3].ids), len(buckets[4].ids)),
			NodeIDs:     combined,
		})
	}

	synSource := filepath.Join(repoRoot, ".axoloom-blueprint:"+project)
	return st.SaveBlueprint(synSource, project, layerRecs, tourRecs)
}

func SynthesizeAllBlueprints(st *store.Store, repos []string) {
	seen := map[string]bool{}
	for _, r := range repos {
		absRoot, err := filepath.Abs(r)
		if err != nil {
			continue
		}
		proj := filepath.Base(absRoot)
		if seen[proj] {
			continue
		}
		seen[proj] = true
		_ = SynthesizeProjectBlueprint(st, proj, absRoot)
	}
}

func classifyCorticalTier(n store.Node, queriesTable, providesEndpoint bool) int {
	if n.Kind == "note" {
		return 0
	}
	lowerPath := strings.ToLower(filepath.ToSlash(n.Path))
	lowerName := strings.ToLower(n.Name)

	if isTestFileOrSymbol(lowerPath, lowerName) {
		return 4
	}
	if n.Kind == "table" || queriesTable ||
		strings.Contains(lowerPath, "/store/") || strings.Contains(lowerPath, "/repository/") ||
		strings.Contains(lowerPath, "/migrations/") || strings.Contains(lowerPath, "/db/") ||
		strings.HasSuffix(lowerPath, ".sql") {
		return 3
	}
	if n.Kind == "endpoint" || providesEndpoint ||
		strings.Contains(lowerPath, "/cmd/") || strings.Contains(lowerPath, "/handler") ||
		strings.Contains(lowerPath, "/routes") || strings.Contains(lowerPath, "/controller") ||
		strings.Contains(lowerPath, "/webui/") || strings.Contains(lowerPath, "/mcp/") ||
		strings.Contains(lowerPath, "/pages/") || strings.Contains(lowerPath, "/screens/") ||
		lowerName == "main" {
		return 1
	}
	return 2
}

func isTestFileOrSymbol(lowerPath, lowerName string) bool {
	return strings.HasSuffix(lowerPath, "_test.go") ||
		strings.Contains(lowerPath, ".test.") ||
		strings.Contains(lowerPath, ".spec.") ||
		strings.HasSuffix(lowerPath, "_test.dart") ||
		strings.Contains(lowerPath, "/__tests__/") ||
		strings.Contains(lowerPath, "/test/") ||
		strings.Contains(lowerPath, "/tests/") ||
		strings.HasPrefix(lowerName, "test")
}

func traceExecutionChain(startID string, nodeMap map[string]store.Node, outAdj map[string][]store.Edge, maxNodes int) []string {
	chain := []string{startID}
	visited := map[string]bool{startID: true}
	queue := []string{startID}

	for len(queue) > 0 && len(chain) < maxNodes {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range outAdj[cur] {
			if e.DstID == "" || visited[e.DstID] {
				continue
			}
			if _, ok := nodeMap[e.DstID]; !ok {
				continue
			}
			if e.Rel == "calls" || e.Rel == "provides_endpoint" || e.Rel == "queries_table" || e.Rel == "calls_endpoint" {
				visited[e.DstID] = true
				chain = append(chain, e.DstID)
				queue = append(queue, e.DstID)
				if len(chain) >= maxNodes {
					break
				}
			}
		}
	}
	return chain
}
