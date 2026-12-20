package mcp

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/r17v/axoloom/internal/gitops"
	"github.com/r17v/axoloom/internal/guard"
	"github.com/r17v/axoloom/internal/handoff"
	"github.com/r17v/axoloom/internal/indexer"
	"github.com/r17v/axoloom/internal/memory"
	"github.com/r17v/axoloom/internal/pdfextract"
	"github.com/r17v/axoloom/internal/store"
)

type servedSpan struct {
	SHA256    string
	LineStart int
	LineEnd   int
	Symbol    string
}

type Server struct {
	Store          *store.Store
	WorkDir        string
	Vault          string
	Repos          []string
	ProjectAliases map[string]string
	TokenBudget    int
	MemoryDir      string
	SkillsDirs     []string
	mu             sync.Mutex
	lastIndexedAt  time.Time
	servedSpans    map[string]servedSpan
	bootSnapshots  map[string][]store.Directive
}

func contentSHA12(raw []byte) string {
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:6])
}

// checkAndMarkServed implements prove-it cross-call SHA deduplication:
// returns (true, pointer) ONLY if the exact span was already delivered in this session,
// spans >= minLines, and the file's content bytes are SHA-identical.
func (s *Server) checkAndMarkServed(key, sha, label string, start, end, minLines int, force bool) (bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.servedSpans == nil {
		s.servedSpans = map[string]servedSpan{}
	}
	spanLen := end - start + 1
	if !force && spanLen >= minLines {
		if prev, ok := s.servedSpans[key]; ok && prev.SHA256 == sha {
			return true, fmt.Sprintf("[already delivered in this session (%s lines %d-%d, file unchanged sha256:%s); pass force=true to re-emit]", label, start, end, sha)
		}
	}
	s.servedSpans[key] = servedSpan{SHA256: sha, LineStart: start, LineEnd: end, Symbol: label}
	return false, ""
}

func marshalCompact(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolCallParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

func (s *Server) ServeStdio(in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(out)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			continue
		}
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}
		resp := s.handleRequest(req)
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func (s *Server) handleRequest(req rpcRequest) rpcResponse {
	return s.handleRequestForSession(req, "stdio")
}

func (s *Server) handleRequestForSession(req rpcRequest, sessionID string) rpcResponse {
	switch req.Method {
	case "initialize":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities": map[string]any{
					"tools":     map[string]any{},
					"resources": map[string]any{},
					"prompts":   map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    "axoloom",
					"version": "0.8.0",
				},
			},
		}

	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}

	case "resources/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"resources": resourceDefinitions()},
		}

	case "resources/read":
		var rp struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &rp); err != nil || strings.TrimSpace(rp.URI) == "" {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "uri is required"},
			}
		}
		text, mime, err := s.readResource(strings.TrimSpace(rp.URI))
		if err != nil {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: err.Error()},
			}
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"contents": []map[string]any{
					{"uri": rp.URI, "mimeType": mime, "text": text},
				},
			},
		}

	case "prompts/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"prompts": promptDefinitions()},
		}

	case "prompts/get":
		var pp struct {
			Name      string            `json:"name"`
			Arguments map[string]string `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &pp); err != nil || strings.TrimSpace(pp.Name) == "" {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "prompt name is required"},
			}
		}
		desc, msgText, err := s.renderPrompt(strings.TrimSpace(pp.Name), pp.Arguments)
		if err != nil {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: err.Error()},
			}
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"description": desc,
				"messages": []map[string]any{
					{
						"role": "user",
						"content": map[string]any{
							"type": "text",
							"text": msgText,
						},
					},
				},
			},
		}

	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": toolDefinitions(),
			},
		}

	case "tools/call":
		var p toolCallParams
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid tool arguments"},
			}
		}
		text, isErr := s.executeToolForSession(p.Name, p.Arguments, sessionID)
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": text},
				},
				"isError": isErr,
			},
		}

	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
		}
	}
}

func (s *Server) vaultRoot() string {
	if strings.TrimSpace(s.Vault) != "" {
		return s.Vault
	}
	return s.WorkDir
}

func (s *Server) repoRoots() []string {
	if len(s.Repos) > 0 {
		return s.Repos
	}
	if strings.TrimSpace(s.WorkDir) != "" {
		return []string{s.WorkDir}
	}
	return nil
}

func (s *Server) vaultOpts() indexer.VaultIndexOptions {
	return indexer.VaultIndexOptions{
		Repos:          s.repoRoots(),
		ProjectAliases: s.ProjectAliases,
	}
}

// ensureFreshIndex performs a bounded incremental SHA-256 sync when at least minAge has elapsed
// so long-lived stdio MCP sessions always reflect newly edited source files and notes.
func (s *Server) ensureFreshIndex(minAge time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.lastIndexedAt.IsZero() && time.Since(s.lastIndexedAt) < minAge {
		return
	}
	_, _ = s.Store.PruneMissingFiles()
	changed := 0
	if v := s.vaultRoot(); v != "" {
		n, _ := indexer.IndexVaultWithOptions(s.Store, v, s.vaultOpts())
		changed += n
	}
	for _, r := range s.repoRoots() {
		n, _ := indexer.IndexCodeRepo(s.Store, r)
		changed += n
	}
	if changed > 0 {
		_ = s.Store.ResolveEdges()
		indexer.SynthesizeAllBlueprints(s.Store, s.repoRoots())
	}
	s.lastIndexedAt = time.Now()
}

// ExecuteTool exposes MCP tool execution for both stdio JSON-RPC and direct CLI callers.
func (s *Server) ExecuteTool(name string, args map[string]any) (string, bool) {
	return s.executeToolForSession(name, args, "stdio")
}

func (s *Server) executeTool(name string, args map[string]any) (string, bool) {
	return s.executeToolForSession(name, args, "stdio")
}

func (s *Server) frozenDirectives(sessionID, proj string, refresh bool) ([]store.Directive, bool) {
	key := sessionID + "::" + strings.ToLower(strings.TrimSpace(proj))
	s.mu.Lock()
	if !refresh && s.bootSnapshots != nil {
		if snap, ok := s.bootSnapshots[key]; ok {
			s.mu.Unlock()
			return snap, true
		}
	}
	s.mu.Unlock()

	dirs, _ := s.Store.ListDirectives(proj)
	s.mu.Lock()
	if s.bootSnapshots == nil {
		s.bootSnapshots = map[string][]store.Directive{}
	}
	s.bootSnapshots[key] = dirs
	s.mu.Unlock()
	return dirs, false
}

func (s *Server) executeToolForSession(name string, args map[string]any, sessionID string) (string, bool) {
	strArg := func(k string) string {
		if v, ok := args[k]; ok && v != nil {
			return fmt.Sprint(v)
		}
		return ""
	}
	intArg := func(k string, def int) int {
		if v, ok := args[k]; ok {
			switch n := v.(type) {
			case float64:
				return int(n)
			case int:
				return n
			}
		}
		return def
	}
	boolArg := func(k string) bool {
		if v, ok := args[k]; ok {
			if b, ok2 := v.(bool); ok2 {
				return b
			}
		}
		return false
	}

	switch name {
	case "axoloom_session_boot":
		s.ensureFreshIndex(30 * time.Second)
		proj := strArg("project")
		query := strArg("query")
		projLower := strings.ToLower(strings.TrimSpace(proj))
		dirs, cachedSnap := s.frozenDirectives(sessionID, proj, boolArg("refresh_snapshot"))
		if len(dirs) > 0 {
			ids := make([]int64, 0, len(dirs))
			for _, d := range dirs {
				ids = append(ids, d.ID)
			}
			s.Store.TouchDirectives(ids)
		}
		guardLimit := 6
		if projLower == "" {
			guardLimit = 4
		}
		guards, _ := s.Store.ListGuardrails(proj, guardLimit)
		if projLower == "" {
			for i := range guards {
				guards[i].Body = store.TruncateUTF8(guards[i].Body, 220)
			}
		}
		handoffs := handoff.ReadLatestCheckpoints(s.WorkDir, s.vaultRoot())
		for i := range handoffs {
			handoffs[i].Latest = store.TruncateUTF8(handoffs[i].Latest, 200)
		}
		drift, _ := s.Store.ComputeDriftReport(s.repoRoots(), proj)
		board := s.Store.ProjectStatusDigest(proj)
		if len(board) > 8 {
			board = board[:8]
		}

		// Only report dirty repos (or the active locked project repo) to keep boot token-lean
		allGit := gitops.InspectAll(s.vaultRoot(), s.repoRoots())
		filteredGit := make([]gitops.RepoState, 0, 4)
		for _, gs := range allGit {
			isMatch := projLower != "" && strings.EqualFold(strings.TrimSpace(gs.Name), projLower)
			isDirty := !gs.Clean || len(gs.Changes) > 0 || gs.Ahead > 0 || gs.Behind > 0
			if isMatch || (projLower == "" && isDirty) || (projLower != "" && gs.Kind == "vault" && isDirty) {
				if len(gs.Changes) > 6 {
					gs.Changes = gs.Changes[:6]
				}
				filteredGit = append(filteredGit, gs)
			}
		}

		dirtyFiles := drift.DirtyFiles
		dirtyTotal := len(dirtyFiles)
		if len(dirtyFiles) > 10 {
			dirtyFiles = dirtyFiles[:10]
		}
		brokenDocs := drift.BrokenSynapses
		if len(brokenDocs) > 8 {
			brokenDocs = brokenDocs[:8]
		}

		// When unscoped, send compact directive index (full bodies live in AGENTS.md); when scoped, send full bodies
		var dirPayload any = dirs
		if projLower == "" && len(dirs) > 0 {
			type compactDir struct {
				ID       int64  `json:"id"`
				Scope    string `json:"scope"`
				Category string `json:"category"`
				Title    string `json:"title"`
			}
			cd := make([]compactDir, 0, len(dirs))
			for _, d := range dirs {
				cd = append(cd, compactDir{ID: d.ID, Scope: d.Scope, Category: d.Category, Title: d.Title})
			}
			dirPayload = cd
		}

		payload := map[string]any{
			"project":         proj,
			"directives":      dirPayload,
			"snapshot_cached": cachedSnap,
			"guardrails":      guards,
			"project_board":   board,
			"git_repos":       filteredGit,
			"handoffs":        handoffs,
			"dirty_files":     dirtyFiles,
			"broken_docs":     brokenDocs,
		}
		if len(drift.StaleMemories) > 0 {
			payload["stale_memories"] = drift.StaleMemories
		}
		if cands, cerr := s.Store.ListDirectivesByStatus(proj, "candidate"); cerr == nil && len(cands) > 0 {
			payload["pending_candidates"] = cands
		}
		if len(s.SkillsDirs) > 0 {
			if sk := memory.ScanSkillsIndex(s.SkillsDirs); len(sk) > 0 {
				payload["skills_index"] = sk
			}
		}
		if dirtyTotal > len(dirtyFiles) {
			payload["dirty_total"] = dirtyTotal
		}
		if projLower == "" {
			projects, _ := s.Store.ProjectSummaries()
			if len(projects) > 16 {
				projects = projects[:16]
			}
			payload["project_index"] = projects
		}
		if strings.TrimSpace(query) != "" {
			bootBudget := s.TokenBudget
			if bootBudget > 1000 {
				bootBudget = 1000
			}
			if pkt, err := s.Store.BuildContextPacket(query, proj, bootBudget); err == nil {
				// Avoid duplicating directives & guardrails already emitted at top level
				pkt.Directives = nil
				pkt.Guardrails = nil
				payload["context_packet"] = pkt
			}
		}
		return marshalCompact(payload), false

	case "axoloom_remember":
		title := strArg("title")
		body := strArg("body")
		scope := strArg("scope")
		category := strArg("category")
		kind := strArg("kind")
		evidencePaths := strArg("evidence_paths")
		if title == "" || body == "" {
			return "both title and body are required", true
		}
		res, err := s.Store.SaveDirectiveEx(store.DirectiveInput{
			Scope:         scope,
			Category:      category,
			Kind:          kind,
			Status:        "active",
			Title:         title,
			Body:          body,
			Source:        "agent-remember",
			EvidencePaths: evidencePaths,
		})
		if err != nil {
			return err.Error(), true
		}
		if strings.TrimSpace(s.MemoryDir) != "" {
			_, _ = memory.SyncToMarkdown(s.Store, s.MemoryDir)
		}
		out := map[string]any{
			"ok":        true,
			"directive": res.Directive,
		}
		if res.SupersededID > 0 {
			out["superseded_id"] = res.SupersededID
		}
		if len(res.SimilarActive) > 0 {
			out["similar_active"] = res.SimilarActive
		}
		return marshalCompact(out), false

	case "axoloom_recall_episodes":
		query := strArg("query")
		proj := strArg("project")
		kind := strArg("kind")
		days := intArg("days", 0)
		limit := intArg("limit", 8)
		eps, err := s.Store.SearchEpisodes(query, proj, kind, days, limit)
		if err != nil {
			return err.Error(), true
		}
		return marshalCompact(map[string]any{"episodes": eps}), false

	case "axoloom_reflect":
		task := strings.TrimSpace(strArg("task"))
		if task == "" {
			return "task is required", true
		}
		proj := strArg("project")
		corr := strings.TrimSpace(strArg("user_correction"))
		epKind := "reflection"
		if corr != "" {
			epKind = "correction"
		}
		ep, err := s.Store.RecordEpisode(store.Episode{
			Project:        proj,
			Device:         strArg("device"),
			Kind:           epKind,
			Task:           task,
			RootCause:      strArg("root_cause"),
			Solution:       strArg("solution"),
			UserCorrection: corr,
			FilesTouched:   strArg("files_touched"),
			CommitSHA:      strArg("commit_sha"),
		})
		if err != nil {
			return err.Error(), true
		}
		repeatCount := 0
		if corr != "" {
			if matches, merr := s.Store.FindSimilarCorrections(proj, corr, 10); merr == nil {
				repeatCount = len(matches)
			}
		}
		propTitle := strings.TrimSpace(strArg("propose_title"))
		propBody := strings.TrimSpace(strArg("propose_body"))
		var cand *store.Directive
		candCreated := false
		if repeatCount >= 2 || (propTitle != "" && propBody != "") {
			if propTitle == "" {
				propTitle = store.TruncateUTF8("Repeated correction: "+corr, 72)
			}
			if propBody == "" {
				propBody = corr
				if ep.Solution != "" {
					propBody += " (Verified fix: " + ep.Solution + ")"
				}
			}
			scope := proj
			if strings.TrimSpace(scope) == "" {
				scope = "global"
			}
			saved, serr := s.Store.SaveDirectiveEx(store.DirectiveInput{
				Scope:         scope,
				Category:      "workflow",
				Kind:          "candidate",
				Status:        "candidate",
				Title:         propTitle,
				Body:          propBody,
				Source:        "agent-reflect",
				EvidencePaths: ep.FilesTouched,
			})
			if serr == nil {
				c := saved.Directive
				cand = &c
				candCreated = true
			}
		}
		out := map[string]any{
			"episode":           ep,
			"repeat_count":      repeatCount,
			"candidate_created": candCreated,
		}
		if cand != nil {
			out["candidate"] = cand
		}
		return marshalCompact(out), false

	case "axoloom_memory_manage":
		action := strings.ToLower(strings.TrimSpace(strArg("action")))
		switch action {
		case "list_candidates":
			cands, err := s.Store.ListDirectivesByStatus(strArg("scope"), "candidate")
			if err != nil {
				return err.Error(), true
			}
			return marshalCompact(map[string]any{"candidates": cands}), false
		case "approve":
			d, err := s.Store.ApproveDirective(int64(intArg("id", 0)), strArg("kind"))
			if err != nil {
				return err.Error(), true
			}
			if strings.TrimSpace(s.MemoryDir) != "" {
				_, _ = memory.SyncToMarkdown(s.Store, s.MemoryDir)
			}
			return marshalCompact(map[string]any{"ok": true, "directive": d}), false
		case "reject":
			id := int64(intArg("id", 0))
			if err := s.Store.ArchiveDirective(id); err != nil {
				return err.Error(), true
			}
			return marshalCompact(map[string]any{"ok": true, "archived_id": id}), false
		case "supersede":
			res, err := s.Store.SupersedeDirective(int64(intArg("id", 0)), store.DirectiveInput{
				Scope:         strArg("scope"),
				Category:      strArg("category"),
				Kind:          strArg("kind"),
				Title:         strArg("title"),
				Body:          strArg("body"),
				Source:        "agent-memory-manage",
				EvidencePaths: strArg("evidence_paths"),
			})
			if err != nil {
				return err.Error(), true
			}
			if strings.TrimSpace(s.MemoryDir) != "" {
				_, _ = memory.SyncToMarkdown(s.Store, s.MemoryDir)
			}
			return marshalCompact(res), false
		case "sync_markdown":
			dir := strings.TrimSpace(s.MemoryDir)
			if dir == "" {
				dir = filepath.Join(s.WorkDir, ".axoloom", "memory")
			}
			res, err := memory.SyncToMarkdown(s.Store, dir)
			if err != nil {
				return err.Error(), true
			}
			return marshalCompact(res), false
		case "import_markdown":
			dir := strings.TrimSpace(s.MemoryDir)
			if dir == "" {
				dir = filepath.Join(s.WorkDir, ".axoloom", "memory")
			}
			n, err := memory.ImportFromMarkdown(s.Store, dir)
			if err != nil {
				return err.Error(), true
			}
			return marshalCompact(map[string]any{"ok": true, "imported": n, "dir": dir}), false
		default:
			return "unknown action (expected list_candidates|approve|reject|supersede|sync_markdown|import_markdown)", true
		}

	case "axoloom_drift_radar":
		s.ensureFreshIndex(15 * time.Second)
		proj := strArg("project")
		rep, err := s.Store.ComputeDriftReport(s.repoRoots(), proj)
		if err != nil {
			return err.Error(), true
		}
		return marshalCompact(rep), false

	case "axoloom_context":
		s.ensureFreshIndex(30 * time.Second)
		query := strArg("query")
		if query == "" {
			return "query is required", true
		}
		proj := strArg("project")
		budget := intArg("budget_tokens", s.TokenBudget)
		pkt, err := s.Store.BuildContextPacket(query, proj, budget)
		if err != nil {
			return err.Error(), true
		}
		return marshalCompact(pkt), false

	case "axoloom_blast_radius":
		s.ensureFreshIndex(30 * time.Second)
		target := strArg("target")
		if target == "" {
			return "target is required", true
		}
		proj := strArg("project")
		rep, err := s.Store.BlastRadiusScoped(target, proj)
		if err != nil {
			return err.Error(), true
		}
		return marshalCompact(rep), false

	case "axoloom_handoff_write":
		dev := strArg("device")
		summary := strArg("summary")
		path, err := handoff.WriteCheckpoint(s.WorkDir, dev, summary)
		if err != nil {
			return err.Error(), true
		}
		_, _ = s.Store.RecordEpisode(store.Episode{
			Project: strArg("project"),
			Device:  dev,
			Kind:    "handoff",
			Task:    summary,
		})
		return fmt.Sprintf("Checkpoint saved to %s", path), false

	case "axoloom_guard_audit":
		target := strings.TrimSpace(strArg("path"))
		if target == "" {
			target = s.WorkDir
		} else {
			allowed := isSafeWithin(s.WorkDir, target) || isSafeWithin(s.vaultRoot(), target)
			if !allowed {
				for _, r := range s.repoRoots() {
					if isSafeWithin(r, target) {
						allowed = true
						break
					}
				}
			}
			if !allowed {
				return "path must reside within configured workspace, vault, or repositories", true
			}
		}
		rep, err := guard.AuditPath(target, nil)
		if err != nil {
			return err.Error(), true
		}
		return marshalCompact(rep), false

	case "axoloom_trace_path":
		from := strArg("from")
		to := strArg("to")
		if from == "" || to == "" {
			return "both from and to parameters are required", true
		}
		pr, err := s.Store.FindNeuralPath(s.vaultRoot(), from, to)
		if err != nil {
			return err.Error(), true
		}
		return marshalCompact(pr), false

	case "axoloom_architecture_map":
		s.ensureFreshIndex(30 * time.Second)
		proj := strArg("project")
		detail := strings.ToLower(strings.TrimSpace(strArg("detail")))
		layers, tours, err := s.Store.ListBlueprint(proj)
		if err != nil {
			return err.Error(), true
		}
		if detail == "full" {
			resp := map[string]any{
				"project": proj,
				"layers":  layers,
				"tours":   tours,
			}
			if strings.TrimSpace(proj) != "" {
				if onboard, oerr := s.Store.BuildProjectOnboarding(proj); oerr == nil {
					resp["onboarding"] = onboard
				}
			}
			return marshalCompact(resp), false
		}
		// Default compact mode (<= 1,500 tokens): layer counts + sample symbols + full execution walkthroughs
		type compactLayer struct {
			Name        string   `json:"name"`
			Project     string   `json:"project,omitempty"`
			Description string   `json:"description"`
			NodeCount   int      `json:"node_count"`
			SampleNodes []string `json:"sample_nodes,omitempty"`
		}
		compactLayers := make([]compactLayer, 0, len(layers))
		for _, l := range layers {
			samples := make([]string, 0, 8)
			for _, nid := range l.NodeIDs {
				if len(samples) >= 8 {
					break
				}
				// Shorten "kind:project:path:name:line" -> "path:name" or note basename
				parts := strings.Split(nid, ":")
				switch {
				case len(parts) >= 4:
					samples = append(samples, filepath.Base(parts[2])+":"+parts[3])
				case len(parts) == 3:
					samples = append(samples, parts[2])
				case len(parts) == 2:
					samples = append(samples, filepath.Base(parts[1]))
				default:
					samples = append(samples, nid)
				}
			}
			compactLayers = append(compactLayers, compactLayer{
				Name:        l.Name,
				Project:     l.Project,
				Description: l.Description,
				NodeCount:   len(l.NodeIDs),
				SampleNodes: samples,
			})
		}
		type compactTour struct {
			Order       int    `json:"order"`
			Title       string `json:"title"`
			Description string `json:"description"`
			StepCount   int    `json:"step_count"`
		}
		compactTours := make([]compactTour, 0, len(tours))
		for _, t := range tours {
			compactTours = append(compactTours, compactTour{
				Order:       t.Order,
				Title:       t.Title,
				Description: t.Description,
				StepCount:   len(t.NodeIDs),
			})
		}
		resp := map[string]any{
			"project": proj,
			"detail":  "compact",
			"layers":  compactLayers,
			"tours":   compactTours,
		}
		if strings.TrimSpace(proj) != "" {
			if onboard, oerr := s.Store.BuildProjectOnboarding(proj); oerr == nil {
				resp["onboarding"] = onboard
			}
		}
		return marshalCompact(resp), false

	case "axoloom_diff_impact":
		s.ensureFreshIndex(10 * time.Second)
		proj := strings.ToLower(strings.TrimSpace(strArg("project")))
		states := gitops.InspectAll(s.vaultRoot(), s.repoRoots())
		type fileImpactEntry struct {
			Repo       string          `json:"repo"`
			Status     string          `json:"status"`
			RelPath    string          `json:"rel_path"`
			Symbols    []string        `json:"symbols,omitempty"`
			Callers    []store.CodeHit `json:"upstream_callers,omitempty"`
			Tests      []string        `json:"related_tests,omitempty"`
			VaultNotes []store.NoteHit `json:"linked_notes,omitempty"`
		}
		var impacts []fileImpactEntry
		for _, st := range states {
			if proj != "" && st.Kind != "vault" && !strings.EqualFold(strings.TrimSpace(st.Name), proj) {
				continue
			}
			for _, ch := range st.Changes {
				blastScope := st.Name
				if st.Kind == "vault" {
					blastScope = proj
				}
				br, _ := s.Store.BlastRadiusScoped(ch.RelPath, blastScope)
				var syms []string
				for _, m := range br.MatchedNodes {
					if m.Kind != "file" && len(syms) < 8 {
						syms = append(syms, m.Name)
					}
				}
				callers := br.Callers
				if len(callers) > 8 {
					callers = callers[:8]
				}
				impacts = append(impacts, fileImpactEntry{
					Repo:       st.Name,
					Status:     ch.Status,
					RelPath:    ch.RelPath,
					Symbols:    syms,
					Callers:    callers,
					Tests:      br.RelatedTests,
					VaultNotes: br.LinkedNotes,
				})
				if len(impacts) >= 24 {
					break
				}
			}
		}
		var changedPaths []string
		for _, imp := range impacts {
			changedPaths = append(changedPaths, imp.RelPath)
		}
		var affectedTests []store.AffectedTest
		if len(changedPaths) > 0 {
			if aff, aerr := s.Store.FindAffectedTests(proj, changedPaths); aerr == nil {
				affectedTests = aff.Tests
			}
		}
		return marshalCompact(map[string]any{
			"project":        proj,
			"changed_count":  len(impacts),
			"impacts":        impacts,
			"affected_tests": affectedTests,
		}), false

	case "axoloom_explore":
		s.ensureFreshIndex(30 * time.Second)
		query := strings.TrimSpace(strArg("query"))
		if query == "" {
			return "query is required", true
		}
		proj := strings.TrimSpace(strArg("project"))
		budget := intArg("budget_tokens", 1500)
		if budget <= 0 {
			budget = 1500
		}
		if budget < 120 {
			budget = 120
		}
		force := boolArg("force")

		ctxBudget := budget * 45 / 100
		if ctxBudget < 120 {
			ctxBudget = budget
		}
		pkt, err := s.Store.BuildContextPacket(query, proj, ctxBudget)
		if err != nil {
			return err.Error(), true
		}

		type exploredSnippet struct {
			Symbol       string   `json:"symbol"`
			Kind         string   `json:"kind"`
			Project      string   `json:"project"`
			Path         string   `json:"path"`
			LineStart    int      `json:"line_start"`
			LineEnd      int      `json:"line_end"`
			Callers      []string `json:"callers,omitempty"`
			RelatedTests []string `json:"related_tests,omitempty"`
			Deduped      bool     `json:"deduped,omitempty"`
			Code         string   `json:"code"`
		}

		var snippets []exploredSnippet
		sourceBudgetChars := (budget - pkt.EstimatedTokens) * 3
		if sourceBudgetChars < 240 {
			sourceBudgetChars = 240
		}
		usedChars := 0
		seenTarget := map[string]bool{}

		// Prioritize exact/direct function, type, and endpoint hits over table/file hits
		orderedHits := make([]store.CodeHit, 0, len(pkt.CodeSymbols))
		var secondaryHits []store.CodeHit
		for _, h := range pkt.CodeSymbols {
			if h.Kind == "function" || h.Kind == "type" || h.Kind == "endpoint" {
				orderedHits = append(orderedHits, h)
			} else {
				secondaryHits = append(secondaryHits, h)
			}
		}
		orderedHits = append(orderedHits, secondaryHits...)

		for _, hit := range orderedHits {
			if len(snippets) >= 4 || usedChars >= sourceBudgetChars {
				break
			}
			if hit.Path == "" || seenTarget[hit.Path+"|"+hit.Name] {
				continue
			}
			if hit.Kind == "file" && len(orderedHits) > 1 {
				continue
			}
			allowed := false
			for _, r := range s.repoRoots() {
				if isSafeWithin(r, hit.Path) {
					allowed = true
					break
				}
			}
			if !allowed {
				continue
			}
			raw, rerr := os.ReadFile(hit.Path)
			if rerr != nil {
				continue
			}
			seenTarget[hit.Path+"|"+hit.Name] = true
			allLines := strings.Split(string(raw), "\n")
			start := hit.LineStart - 2
			if start < 1 {
				start = 1
			}
			end := hit.LineEnd + 2
			if hit.LineEnd <= hit.LineStart {
				end = min(len(allLines), start+35)
			}
			if end > len(allLines) {
				end = len(allLines)
			}
			maxSpan := 90
			if len(snippets) == 0 && strings.Contains(hit.Via, "exact symbol match") {
				maxSpan = 130
			}
			if end-start > maxSpan {
				end = start + maxSpan
			}

			sha := contentSHA12(raw)
			spanKey := fmt.Sprintf("%s::sym:%s:%d-%d", sessionID, hit.Path, start, end)
			deduped, ptr := s.checkAndMarkServed(spanKey, sha, hit.Name, start, end, 10, force)

			var codeText string
			if deduped {
				codeText = ptr
			} else {
				var sb strings.Builder
				for ln := start; ln <= end; ln++ {
					sb.WriteString(fmt.Sprintf("%4d | %s\n", ln, allLines[ln-1]))
				}
				codeText = sb.String()
			}
			if usedChars+len(codeText) > sourceBudgetChars && len(snippets) > 0 {
				break
			}
			usedChars += len(codeText)

			var relTests []string
			scopeProj := proj
			if scopeProj == "" {
				scopeProj = hit.Project
			}
			if br, berr := s.Store.BlastRadiusScoped(hit.Name, scopeProj); berr == nil {
				relTests = br.RelatedTests
				if len(relTests) > 4 {
					relTests = relTests[:4]
				}
			}
			snippets = append(snippets, exploredSnippet{
				Symbol:       hit.Name,
				Kind:         hit.Kind,
				Project:      hit.Project,
				Path:         hit.Path,
				LineStart:    start,
				LineEnd:      end,
				Callers:      hit.Callers,
				RelatedTests: relTests,
				Deduped:      deduped,
				Code:         codeText,
			})
		}

		// Enforce strict measured final-output token cap against budget_tokens
		exploreResp := struct {
			Query      string            `json:"query"`
			Project    string            `json:"project,omitempty"`
			Guardrails []store.Guardrail `json:"guardrails,omitempty"`
			Notes      []store.NoteHit   `json:"notes,omitempty"`
			CodeSource []exploredSnippet `json:"code_source,omitempty"`
			Symbols    []store.CodeHit   `json:"symbols,omitempty"`
			Crawl      store.CrawlStats  `json:"crawl"`
		}{
			Query:      query,
			Project:    proj,
			Guardrails: pkt.Guardrails,
			Notes:      pkt.Notes,
			CodeSource: snippets,
			Symbols:    pkt.CodeSymbols,
			Crawl:      pkt.Crawl,
		}
		measureExplore := func() (string, int) {
			raw := marshalCompact(exploreResp)
			return raw, store.EstimateTokens(raw)
		}
		rawOut, tokOut := measureExplore()
		if tokOut > budget {
			// 1. Drop redundant symbols list when code_source already carries verbatim hits
			if len(exploreResp.CodeSource) > 0 {
				exploreResp.Symbols = nil
				rawOut, tokOut = measureExplore()
			}
			// 2. Trim tail notes & tail code_source snippets
			for tokOut > budget && len(exploreResp.Notes) > 1 {
				exploreResp.Notes = exploreResp.Notes[:len(exploreResp.Notes)-1]
				rawOut, tokOut = measureExplore()
			}
			for tokOut > budget && len(exploreResp.CodeSource) > 1 {
				exploreResp.CodeSource = exploreResp.CodeSource[:len(exploreResp.CodeSource)-1]
				rawOut, tokOut = measureExplore()
			}
			// 3. Drop remaining notes if verbatim primary source needs space
			if tokOut > budget && len(exploreResp.Notes) > 0 && len(exploreResp.CodeSource) > 0 {
				exploreResp.Notes = nil
				rawOut, tokOut = measureExplore()
			}
			// 4. Trim primary code snippet cleanly on a newline/UTF-8 boundary
			if tokOut > budget && len(exploreResp.CodeSource) > 0 {
				excessBytes := (tokOut - budget) * 3
				code := exploreResp.CodeSource[0].Code
				keepBytes := len(code) - excessBytes - 48
				if keepBytes < 48 {
					keepBytes = 48
				}
				if keepBytes < len(code) {
					cut := store.TruncateUTF8(code, keepBytes)
					if nl := strings.LastIndex(cut, "\n"); nl > 32 {
						cut = cut[:nl] + "\n... [truncated to fit budget_tokens]"
					}
					exploreResp.CodeSource[0].Code = cut
					rawOut, tokOut = measureExplore()
				}
			}
			// 5. Trim verbose guardrail/note bodies for ultra-small budgets
			for round := 0; round < 5 && tokOut > budget; round++ {
				changed := false
				for i := range exploreResp.Guardrails {
					if len(exploreResp.Guardrails[i].Body) > 40 {
						exploreResp.Guardrails[i].Body = store.TruncateUTF8(exploreResp.Guardrails[i].Body, len(exploreResp.Guardrails[i].Body)/2)
						changed = true
					}
				}
				for i := range exploreResp.CodeSource {
					if len(exploreResp.CodeSource[i].Code) > 48 {
						exploreResp.CodeSource[i].Code = store.TruncateUTF8(exploreResp.CodeSource[i].Code, len(exploreResp.CodeSource[i].Code)/2)
						changed = true
					}
				}
				if !changed {
					break
				}
				rawOut, tokOut = measureExplore()
			}
			if tokOut > budget && len(exploreResp.Symbols) > 0 {
				exploreResp.Symbols = nil
				rawOut, tokOut = measureExplore()
			}
			if tokOut > budget && len(exploreResp.Notes) > 0 {
				exploreResp.Notes = nil
				rawOut, tokOut = measureExplore()
			}
		}
		return rawOut, false

	case "axoloom_update_spec_status":
		sel := strings.TrimSpace(strArg("note"))
		newStatus := strings.TrimSpace(strArg("status"))
		if sel == "" || newStatus == "" {
			return "both note and status are required", true
		}
		det, err := s.Store.FindNote(s.vaultRoot(), sel)
		if err != nil {
			return "note not found: " + sel, true
		}
		absVault, _ := filepath.Abs(s.vaultRoot())
		if !isSafeWithin(absVault, det.Path) || !strings.HasSuffix(strings.ToLower(det.Path), ".md") {
			return "target must be a Markdown note inside vault", true
		}
		raw, err := os.ReadFile(det.Path)
		if err != nil {
			return err.Error(), true
		}
		updated := store.UpdateMarkdownFrontmatterStatus(string(raw), newStatus)
		if err := os.WriteFile(det.Path, []byte(updated), 0o644); err != nil {
			return err.Error(), true
		}
		_, _ = indexer.IndexVaultWithOptions(s.Store, s.vaultRoot(), s.vaultOpts())
		_ = s.Store.ResolveEdges()
		return marshalCompact(map[string]any{
			"ok":       true,
			"rel_path": det.RelPath,
			"status":   newStatus,
		}), false

	case "axoloom_upsert_note":
		rel := strings.TrimSpace(strArg("rel_path"))
		content := strArg("content")
		if rel == "" || strings.TrimSpace(content) == "" {
			return "both rel_path and content are required", true
		}
		clean := filepath.Clean(strings.TrimPrefix(filepath.FromSlash(rel), string(filepath.Separator)))
		if clean == "." || strings.HasPrefix(clean, "..") {
			return "invalid rel_path", true
		}
		if !strings.HasSuffix(strings.ToLower(clean), ".md") {
			clean += ".md"
		}
		absVault, err := filepath.Abs(s.vaultRoot())
		if err != nil {
			return err.Error(), true
		}
		full := filepath.Join(absVault, clean)
		if !isSafeWithin(absVault, full) {
			return "path escapes vault root", true
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err.Error(), true
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			return err.Error(), true
		}
		_, _ = indexer.IndexVaultWithOptions(s.Store, s.vaultRoot(), s.vaultOpts())
		_ = s.Store.ResolveEdges()
		return marshalCompact(map[string]any{
			"ok":       true,
			"rel_path": filepath.ToSlash(clean),
		}), false

	case "axoloom_read_note":
		s.ensureFreshIndex(30 * time.Second)
		sel := strings.TrimSpace(strArg("note"))
		if sel == "" {
			return "note title, ID, or relative path is required", true
		}
		det, err := s.Store.FindNote(s.vaultRoot(), sel)
		if err != nil {
			return "note not found: " + sel, true
		}
		absVault, _ := filepath.Abs(s.vaultRoot())
		if !isSafeWithin(absVault, det.Path) {
			return "note path escapes configured vault", true
		}
		raw, err := os.ReadFile(det.Path)
		if err != nil {
			return err.Error(), true
		}
		if strings.HasSuffix(strings.ToLower(det.Path), ".pdf") {
			det.Content = pdfextract.ExtractMarkdown(raw, det.Name)
		} else {
			det.Content = string(raw)
		}
		maxChars := intArg("max_chars", 16000)
		if maxChars > 0 && len(det.Content) > maxChars {
			det.Content = store.TruncateUTF8(det.Content, maxChars) + " [truncated; pass higher max_chars to read remainder]"
		}
		sha := contentSHA12(raw)
		lineCnt := strings.Count(det.Content, "\n") + 1
		if deduped, ptr := s.checkAndMarkServed(sessionID+"::note:"+det.Path, sha, det.Title, 1, lineCnt, 12, boolArg("force")); deduped {
			det.Content = ptr
		}
		return marshalCompact(det), false

	case "axoloom_read_symbol":
		s.ensureFreshIndex(30 * time.Second)
		sym := strings.TrimSpace(strArg("symbol"))
		if sym == "" {
			return "symbol name or file:line target is required", true
		}
		proj := strings.ToLower(strings.TrimSpace(strArg("project")))
		ctxLines := intArg("context_lines", 4)
		if ctxLines < 0 {
			ctxLines = 0
		}
		if ctxLines > 40 {
			ctxLines = 40
		}
		br, err := s.Store.BlastRadiusScoped(sym, proj)
		if err != nil || len(br.MatchedNodes) == 0 {
			return fmt.Sprintf("symbol %q not found in AST index", sym), true
		}
		chosen := br.MatchedNodes[0]
		for _, cand := range br.MatchedNodes {
			if cand.Kind != "file" && (proj == "" || strings.EqualFold(strings.TrimSpace(cand.Project), proj)) {
				chosen = cand
				break
			}
		}
		allowed := false
		for _, r := range s.repoRoots() {
			if isSafeWithin(r, chosen.Path) {
				allowed = true
				break
			}
		}
		if !allowed {
			return "symbol source file resides outside configured code repositories", true
		}
		raw, err := os.ReadFile(chosen.Path)
		if err != nil {
			return err.Error(), true
		}
		allLines := strings.Split(string(raw), "\n")
		start := chosen.LineStart - ctxLines
		if start < 1 {
			start = 1
		}
		end := chosen.LineEnd + ctxLines
		if chosen.LineEnd <= chosen.LineStart {
			end = min(len(allLines), start+45)
		}
		if end > len(allLines) {
			end = len(allLines)
		}
		if end-start > 160 {
			end = start + 160
		}
		sha := contentSHA12(raw)
		spanKey := fmt.Sprintf("%s::sym:%s:%d-%d", sessionID, chosen.Path, start, end)
		deduped, ptr := s.checkAndMarkServed(spanKey, sha, chosen.Name, start, end, 10, boolArg("force"))
		var codeText string
		if deduped {
			codeText = ptr
		} else {
			var snippet strings.Builder
			for ln := start; ln <= end; ln++ {
				snippet.WriteString(fmt.Sprintf("%4d | %s\n", ln, allLines[ln-1]))
			}
			codeText = snippet.String()
		}
		callers := br.Callers
		if len(callers) > 10 {
			callers = callers[:10]
		}
		return marshalCompact(map[string]any{
			"symbol":        chosen.Name,
			"kind":          chosen.Kind,
			"project":       chosen.Project,
			"path":          chosen.Path,
			"line_start":    start,
			"line_end":      end,
			"complexity":    chosen.Complexity,
			"layer":         chosen.Layer,
			"deduped":       deduped,
			"code":          codeText,
			"callers":       callers,
			"related_tests": br.RelatedTests,
			"linked_notes":  br.LinkedNotes,
		}), false

	default:
		return "unknown tool: " + name, true
	}
}

func toolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "axoloom_session_boot",
			"description": "Boot a sovereign session: load standing user directives, project guardrails, latest cross-device handoffs, uncommitted Git diff warnings, and broken doc-to-code drift.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project": map[string]any{"type": "string", "description": "Optional project scope to lock onto."},
					"query":   map[string]any{"type": "string", "description": "Optional initial task query to pre-crawl 3-hop context."},
				},
			},
		},
		{
			"name":        "axoloom_remember",
			"description": "Persist a user preference, architectural rule, taste standard, or correction into Axoloom so all AI models and harnesses (Antigravity, Claude, Codex, OpenCode, Hermes) enforce it immediately.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"title", "body"},
				"properties": map[string]any{
					"title":    map[string]any{"type": "string", "description": "Short imperative rule title."},
					"body":     map[string]any{"type": "string", "description": "Exact directive or constraint to enforce."},
					"scope":    map[string]any{"type": "string", "description": "'global' (default) or a specific project name."},
					"category": map[string]any{"type": "string", "description": "Category: soul, architecture, workflow, security, or taste."},
				},
			},
		},
		{
			"name":        "axoloom_drift_radar",
			"description": "Inspect live uncommitted Git changes, broken Markdown-to-code references (doc drift), and untested critical endpoints or SQL handlers.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project": map[string]any{"type": "string", "description": "Optional project filter."},
				},
			},
		},
		{
			"name":        "axoloom_explore",
			"description": "One-shot surgical codebase + vault explorer: returns line-numbered verbatim source of top relevant symbols, callers, related tests, linked Markdown notes, and permanent guardrails in a single call, with prove-it cross-call SHA deduplication.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]any{
					"query":         map[string]any{"type": "string", "description": "Natural-language question, feature, bug, or symbol/file names."},
					"project":       map[string]any{"type": "string", "description": "Optional project scope filter."},
					"budget_tokens": map[string]any{"type": "integer", "description": "Estimated final-output token cap (~4 chars/token, default 1500)."},
					"force":         map[string]any{"type": "boolean", "description": "Set true to re-emit verbatim source even if already delivered unchanged in this session."},
				},
			},
		},
		{
			"name":        "axoloom_context",
			"description": "Fetch a token-budgeted 3-hop context packet weaving directives, guardrails, Markdown notes, API endpoints, AST functions, and SQL tables.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]any{
					"query":         map[string]any{"type": "string", "description": "Search query (feature, symbol, bug, or topic)."},
					"project":       map[string]any{"type": "string", "description": "Optional project filter."},
					"budget_tokens": map[string]any{"type": "integer", "description": "Max estimated token budget (default 1500)."},
				},
			},
		},
		{
			"name":        "axoloom_blast_radius",
			"description": "Trace callers, importers, related unit tests, and linked Markdown notes for a symbol or file before editing.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"target"},
				"properties": map[string]any{
					"target":  map[string]any{"type": "string", "description": "Function name, type name, SQL table, or file path."},
					"project": map[string]any{"type": "string", "description": "Optional project scope filter to prevent cross-project matches on shared symbol names."},
				},
			},
		},
		{
			"name":        "axoloom_handoff_write",
			"description": "Write a conflict-free session checkpoint to a dedicated per-device handoff channel.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"device", "summary"},
				"properties": map[string]any{
					"device":  map[string]any{"type": "string", "description": "Device channel identifier (e.g., mac, mobile-termux, vps)."},
					"summary": map[string]any{"type": "string", "description": "Concise bullet summary of completed work and next steps."},
				},
			},
		},
		{
			"name":        "axoloom_guard_audit",
			"description": "Scan a directory or file for leaked secrets, hardcoded user paths, missing focus states, and AI slop phrases.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{"type": "string", "description": "Target directory or file path (defaults to workspace root)."},
				},
			},
		},
		{
			"name":        "axoloom_trace_path",
			"description": "Find the shortest synaptic chain connecting two notes, functions, endpoints, or SQL tables.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"from", "to"},
				"properties": map[string]any{
					"from": map[string]any{"type": "string", "description": "Source note title, symbol name, or endpoint."},
					"to":   map[string]any{"type": "string", "description": "Target note title, symbol name, or SQL table."},
				},
			},
		},
		{
			"name":        "axoloom_architecture_map",
			"description": "Retrieve the 5-layer cortical architecture blueprint and step-by-step execution walkthroughs for a project.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project": map[string]any{"type": "string", "description": "Optional project filter."},
					"detail":  map[string]any{"type": "string", "description": "Output verbosity: 'compact' (default, <= 1,500 tokens) or 'full' (all node IDs)."},
				},
			},
		},
		{
			"name":        "axoloom_diff_impact",
			"description": "Compute pre-commit blast radius (modified AST symbols, upstream callers, related tests, and linked vault specs) across all uncommitted Git files.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project": map[string]any{"type": "string", "description": "Optional project filter."},
				},
			},
		},
		{
			"name":        "axoloom_update_spec_status",
			"description": "Update the status frontmatter of a vault specification note (Planned, In Progress, Active, Completed) so Bases and session_boot stay current.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"note", "status"},
				"properties": map[string]any{
					"note":   map[string]any{"type": "string", "description": "Note title or relative path inside vault."},
					"status": map[string]any{"type": "string", "description": "New status value (e.g. Planned, In Progress, Active, Completed)."},
				},
			},
		},
		{
			"name":        "axoloom_upsert_note",
			"description": "Create or update a Markdown note inside the vault and immediately weave its WikiLinks, guardrails, and AST symbol references into the connectome.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"rel_path", "content"},
				"properties": map[string]any{
					"rel_path": map[string]any{"type": "string", "description": "Relative Markdown path inside the vault (e.g. architecture/Auth Flow.md)."},
					"content":  map[string]any{"type": "string", "description": "Full Markdown content."},
				},
			},
		},
		{
			"name":        "axoloom_read_note",
			"description": "Read the full Markdown (or extracted PDF text) of a vault note along with its guardrails, backlinks, outlinks, and woven AST code symbols.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"note"},
				"properties": map[string]any{
					"note":      map[string]any{"type": "string", "description": "Note title, ID, or relative path inside vault."},
					"max_chars": map[string]any{"type": "integer", "description": "Maximum characters to return (default 16000)."},
					"force":     map[string]any{"type": "boolean", "description": "Bypass session SHA deduplication and re-emit full note."},
				},
			},
		},
		{
			"name":        "axoloom_read_symbol",
			"description": "Read the exact line-numbered source code of a single AST function, method, route handler, or type without loading the entire file into context, including its callers and tests.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"symbol"},
				"properties": map[string]any{
					"symbol":        map[string]any{"type": "string", "description": "Exact symbol name (function, method, class, endpoint, or type)."},
					"project":       map[string]any{"type": "string", "description": "Optional project filter when multiple repos define the same symbol."},
					"context_lines": map[string]any{"type": "integer", "description": "Extra surrounding lines above and below the symbol (default 4, max 40)."},
					"force":         map[string]any{"type": "boolean", "description": "Bypass session SHA deduplication and re-emit full symbol source."},
				},
			},
		},
		{
			"name":        "axoloom_recall_episodes",
			"description": "Search past engineering episodes, debugging fixes, handoffs, and user corrections via FTS5 without bloating session boot context.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":   map[string]any{"type": "string", "description": "Keywords or phrase to search in past episodes."},
					"project": map[string]any{"type": "string", "description": "Optional exact project scope."},
					"kind":    map[string]any{"type": "string", "description": "Optional filter: session, handoff, reflection, or correction."},
					"days":    map[string]any{"type": "integer", "description": "Optional recency window in days."},
					"limit":   map[string]any{"type": "integer", "description": "Maximum episodes to return (default 8, max 25)."},
				},
			},
		},
		{
			"name":        "axoloom_reflect",
			"description": "Record a task outcome, root cause, fix, or user correction into episodic memory. Repeated corrections (>=2 matches) automatically propose a candidate rule for user approval.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"task"},
				"properties": map[string]any{
					"task":            map[string]any{"type": "string", "description": "Concise task or incident summary."},
					"project":         map[string]any{"type": "string", "description": "Optional project scope."},
					"device":          map[string]any{"type": "string", "description": "Device or agent identifier."},
					"root_cause":      map[string]any{"type": "string", "description": "Verified root cause."},
					"solution":        map[string]any{"type": "string", "description": "Verified fix or outcome."},
					"user_correction": map[string]any{"type": "string", "description": "Correction or preference stated by the user."},
					"files_touched":   map[string]any{"type": "string", "description": "Comma-separated relative file paths."},
					"commit_sha":      map[string]any{"type": "string", "description": "Optional commit hash."},
					"propose_title":   map[string]any{"type": "string", "description": "Optional candidate rule title awaiting user approval."},
					"propose_body":    map[string]any{"type": "string", "description": "Optional candidate rule body awaiting user approval."},
				},
			},
		},
		{
			"name":        "axoloom_memory_manage",
			"description": "Manage candidate rules, bi-temporal supersedes, and Markdown memory sync/import (approval required before candidates become active).",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"action"},
				"properties": map[string]any{
					"action":         map[string]any{"type": "string", "description": "list_candidates, approve, reject, supersede, sync_markdown, or import_markdown."},
					"id":             map[string]any{"type": "integer", "description": "Directive ID for approve, reject, or supersede."},
					"scope":          map[string]any{"type": "string", "description": "Scope filter or new directive scope."},
					"kind":           map[string]any{"type": "string", "description": "user_profile, project_fact, guardrail, rule, or candidate."},
					"category":       map[string]any{"type": "string", "description": "Directive category."},
					"title":          map[string]any{"type": "string", "description": "New directive title for supersede."},
					"body":           map[string]any{"type": "string", "description": "New directive body for supersede."},
					"evidence_paths": map[string]any{"type": "string", "description": "Comma-separated evidence file paths."},
				},
			},
		},
	}
}

func resourceDefinitions() []map[string]any {
	return []map[string]any{
		{
			"uri":         "axoloom://boot",
			"name":        "Axoloom Session Boot Snapshot",
			"description": "Standing user directives, project guardrails, active Kanban specs, and Git/doc drift.",
			"mimeType":    "application/json",
		},
		{
			"uri":         "axoloom://guardrails",
			"name":        "Permanent Project Guardrails",
			"description": "All extracted [!important] and [!warning] guardrail callouts across the knowledge vault.",
			"mimeType":    "application/json",
		},
		{
			"uri":         "axoloom://drift",
			"name":        "Live Git & Documentation Drift Radar",
			"description": "Uncommitted Git changes, broken doc-to-code references, and untested critical handlers.",
			"mimeType":    "application/json",
		},
		{
			"uri":         "axoloom://projects",
			"name":        "Indexed Project Scopes",
			"description": "Summary of all indexed projects, note counts, AST symbol counts, and guardrail counts.",
			"mimeType":    "application/json",
		},
		{
			"uri":         "axoloom://memory",
			"name":        "Active Memory & Pending Candidates",
			"description": "Active bi-temporal directives, pending candidate rules awaiting approval, and recent episodic memories.",
			"mimeType":    "application/json",
		},
	}
}

func (s *Server) readResource(uri string) (string, string, error) {
	switch uri {
	case "axoloom://memory":
		active, _ := s.Store.ListDirectivesByStatus("", "active")
		cands, _ := s.Store.ListDirectivesByStatus("", "candidate")
		eps, _ := s.Store.SearchEpisodes("", "", "", 30, 12)
		out, _ := json.MarshalIndent(map[string]any{
			"active_directives":  active,
			"pending_candidates": cands,
			"recent_episodes":    eps,
		}, "", "  ")
		return string(out), "application/json", nil
	case "axoloom://boot":
		txt, _ := s.executeTool("axoloom_session_boot", map[string]any{})
		return txt, "application/json", nil
	case "axoloom://guardrails":
		s.ensureFreshIndex(3 * time.Second)
		guards, err := s.Store.ListGuardrails("", 50)
		if err != nil {
			return "", "", err
		}
		out, _ := json.MarshalIndent(map[string]any{"guardrails": guards}, "", "  ")
		return string(out), "application/json", nil
	case "axoloom://drift":
		txt, _ := s.executeTool("axoloom_drift_radar", map[string]any{})
		return txt, "application/json", nil
	case "axoloom://projects":
		s.ensureFreshIndex(3 * time.Second)
		projects, err := s.Store.ProjectSummaries()
		if err != nil {
			return "", "", err
		}
		out, _ := json.MarshalIndent(map[string]any{"projects": projects}, "", "  ")
		return string(out), "application/json", nil
	default:
		return "", "", fmt.Errorf("unknown resource URI: %s", uri)
	}
}

func promptDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "axoloom-boot",
			"description": "Lock onto a project scope and load standing directives, guardrails, and 3-hop context before coding.",
			"arguments": []map[string]any{
				{"name": "project", "description": "Project name to lock onto", "required": false},
				{"name": "task", "description": "Task or feature description", "required": false},
			},
		},
		{
			"name":        "axoloom-precommit-review",
			"description": "Audit uncommitted Git changes with AST blast-radius impact, related unit tests, and linked vault specs.",
			"arguments": []map[string]any{
				{"name": "project", "description": "Optional project filter", "required": false},
			},
		},
	}
}

func (s *Server) renderPrompt(name string, args map[string]string) (string, string, error) {
	switch name {
	case "axoloom-boot":
		proj := args["project"]
		task := args["task"]
		bootJSON, _ := s.executeTool("axoloom_session_boot", map[string]any{
			"project": proj,
			"query":   task,
		})
		return "Axoloom sovereign session boot context",
			"Use the following verified Axoloom session boot snapshot (standing directives, permanent guardrails, project board, and AST context) to execute the task without blind file reads:\n\n```json\n" + bootJSON + "\n```",
			nil
	case "axoloom-precommit-review":
		proj := args["project"]
		impactJSON, _ := s.executeTool("axoloom_diff_impact", map[string]any{"project": proj})
		return "Axoloom pre-commit AST blast-radius review",
			"Review all uncommitted changes below, verify upstream callers and linked vault specs, and run listed unit tests quietly before committing:\n\n```json\n" + impactJSON + "\n```",
			nil
	default:
		return "", "", fmt.Errorf("unknown prompt: %s", name)
	}
}

func isSafeWithin(root, target string) bool {
	if strings.TrimSpace(root) == "" || strings.TrimSpace(target) == "" {
		return false
	}
	absRoot, err1 := filepath.Abs(root)
	absTarget, err2 := filepath.Abs(target)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	realRoot, rerr := filepath.EvalSymlinks(absRoot)
	if rerr != nil {
		realRoot = absRoot
	}
	probe := absTarget
	var tail []string
	for {
		if resolved, perr := filepath.EvalSymlinks(probe); perr == nil {
			fullResolved := resolved
			for i := len(tail) - 1; i >= 0; i-- {
				fullResolved = filepath.Join(fullResolved, tail[i])
			}
			relReal, relErr := filepath.Rel(realRoot, fullResolved)
			if relErr != nil {
				return false
			}
			return relReal != ".." && !strings.HasPrefix(relReal, ".."+string(filepath.Separator))
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
		tail = append(tail, filepath.Base(probe))
		probe = parent
	}
	return false
}
