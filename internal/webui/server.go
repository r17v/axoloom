package webui

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/r17v/axoloom/internal/clipper"
	"github.com/r17v/axoloom/internal/handoff"
	"github.com/r17v/axoloom/internal/harness"
	"github.com/r17v/axoloom/internal/indexer"
	"github.com/r17v/axoloom/internal/mcp"
	"github.com/r17v/axoloom/internal/packs"
	"github.com/r17v/axoloom/internal/pdfextract"
	"github.com/r17v/axoloom/internal/store"
)

//go:embed static/*
var staticFS embed.FS

type Server struct {
	Store           *store.Store
	WorkDir         string
	AllowedHost     string
	Config          packs.Config
	mu              sync.Mutex
	watcherActive   bool
	lastCrawledAt   time.Time
	lastFingerprint string
	autoCrawlRuns   int
}

func (s *Server) StartAutoWatcher(interval time.Duration) {
	if interval <= 0 {
		interval = 15 * time.Second
	}
	s.mu.Lock()
	if s.watcherActive {
		s.mu.Unlock()
		return
	}
	s.watcherActive = true
	s.lastCrawledAt = time.Now().UTC()
	s.lastFingerprint = s.scanFingerprint()
	s.mu.Unlock()

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for range ticker.C {
			fp := s.scanFingerprint()
			s.mu.Lock()
			changed := fp != s.lastFingerprint
			s.mu.Unlock()
			if !changed {
				continue
			}

			s.mu.Lock()
			_, _ = s.Store.PruneMissingFiles()
			if s.Config.Vault != "" {
				_, _ = s.indexVault()
			}
			for _, repo := range s.Config.Repos {
				_, _ = indexer.IndexCodeRepo(s.Store, repo)
			}
			_ = s.Store.ResolveEdges()
			indexer.SynthesizeAllBlueprints(s.Store, s.Config.Repos)
			s.lastFingerprint = fp
			s.lastCrawledAt = time.Now().UTC()
			s.autoCrawlRuns++
			s.mu.Unlock()
		}
	}()
}

// scanFingerprint hashes file count, max mtime, total bytes, and git HEAD refs so creates, edits,
// deletions, and git checkout rollbacks all trigger incremental re-indexing.
func (s *Server) scanFingerprint() string {
	var fileCount int64
	var totalBytes int64
	var maxModNano int64
	h := sha256.New()

	roots := make([]string, 0, 1+len(s.Config.Repos))
	if s.Config.Vault != "" {
		roots = append(roots, s.Config.Vault)
	}
	roots = append(roots, s.Config.Repos...)

	for _, r := range roots {
		if rawHead, err := os.ReadFile(filepath.Join(r, ".git", "HEAD")); err == nil {
			h.Write([]byte(r))
			h.Write(rawHead)
			ref := strings.TrimSpace(string(rawHead))
			if strings.HasPrefix(ref, "ref: ") {
				refPath := filepath.Join(r, ".git", filepath.FromSlash(strings.TrimPrefix(ref, "ref: ")))
				if rawRef, rerr := os.ReadFile(refPath); rerr == nil {
					h.Write(rawRef)
				}
			}
		}
		_ = filepath.WalkDir(r, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if d.IsDir() {
				name := d.Name()
				if name == ".git" || name == ".axoloom" || name == "node_modules" || name == "vendor" || name == "dist" || name == "build" || name == ".next" {
					return filepath.SkipDir
				}
				return nil
			}
			if info, ierr := d.Info(); ierr == nil {
				fileCount++
				totalBytes += info.Size()
				if ns := info.ModTime().UnixNano(); ns > maxModNano {
					maxModNano = ns
				}
			}
			return nil
		})
	}
	fmt.Fprintf(h, "|%d|%d|%d", fileCount, totalBytes, maxModNano)
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/meta", s.handleMeta)
	mux.HandleFunc("GET /api/v1/overview", s.handleOverview)
	mux.HandleFunc("GET /api/v1/graph", s.handleGraph)
	mux.HandleFunc("GET /api/v1/blueprint", s.handleBlueprint)
	mux.HandleFunc("GET /api/v1/drift", s.handleDrift)
	mux.HandleFunc("GET /api/v1/directives", s.handleListDirectives)
	mux.HandleFunc("POST /api/v1/directives", s.handleSaveDirective)
	mux.HandleFunc("DELETE /api/v1/directives", s.handleDeleteDirective)
	mux.HandleFunc("GET /api/v1/harness", s.handleInspectHarness)
	mux.HandleFunc("POST /api/v1/harness/sync", s.handleSyncHarness)
	mux.HandleFunc("GET /api/v1/boot", s.handleBoot)
	mux.HandleFunc("GET /api/v1/path", s.handlePath)
	mux.HandleFunc("GET /api/v1/context-packet", s.handleContextPacket)
	mux.HandleFunc("GET /api/v1/tree", s.handleTree)
	mux.HandleFunc("GET /api/v1/note", s.handleGetNote)
	mux.HandleFunc("PUT /api/v1/note", s.handleSaveNote)
	mux.HandleFunc("POST /api/v1/note", s.handleCreateNote)
	mux.HandleFunc("PATCH /api/v1/note", s.handleMoveNote)
	mux.HandleFunc("DELETE /api/v1/note", s.handleDeleteNote)
	mux.HandleFunc("POST /api/v1/clip", s.handleClip)
	mux.HandleFunc("GET /api/v1/templates", s.handleListTemplates)
	mux.HandleFunc("POST /api/v1/templates/render", s.handleRenderTemplate)
	mux.HandleFunc("GET /api/v1/bases", s.handleGetBases)
	mux.HandleFunc("POST /api/v1/bases", s.handleCreateBaseFile)
	mux.HandleFunc("PATCH /api/v1/bases/status", s.handleUpdateNoteStatus)
	mux.HandleFunc("GET /api/v1/canvases", s.handleListCanvases)
	mux.HandleFunc("GET /api/v1/canvas", s.handleGetCanvas)
	mux.HandleFunc("POST /api/v1/canvas", s.handleCreateCanvas)
	mux.HandleFunc("PUT /api/v1/canvas", s.handleSaveCanvas)
	mux.HandleFunc("GET /api/v1/git/status", s.handleGitStatus)
	mux.HandleFunc("GET /api/v1/git/diff", s.handleGitDiff)
	mux.HandleFunc("POST /api/v1/git/commit", s.handleGitCommitVault)
	mux.HandleFunc("POST /api/v1/git/pull", s.handleGitPull)
	mux.HandleFunc("GET /api/v1/autocomplete", s.handleAutocomplete)
	mux.HandleFunc("GET /api/v1/assets", s.handleServeAsset)
	mux.HandleFunc("POST /api/v1/assets", s.handleUploadAsset)
	mux.HandleFunc("GET /api/v1/search", s.handleSearch)
	mux.HandleFunc("GET /api/v1/code", s.handleGetCode)
	mux.HandleFunc("POST /api/v1/reindex", s.handleReindex)
	mux.Handle("/mcp", s.mcpHandler())

	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(sub))
	mux.Handle("/", fileServer)

	return s.withSecurityHeaders(mux)
}

func isExtensionOrigin(origin string) bool {
	return strings.HasPrefix(origin, "chrome-extension://") ||
		strings.HasPrefix(origin, "moz-extension://")
}

func isAllowedOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	return strings.HasPrefix(origin, "http://127.0.0.1:") ||
		origin == "http://127.0.0.1" ||
		strings.HasPrefix(origin, "http://localhost:") ||
		origin == "http://localhost" ||
		strings.HasPrefix(origin, "http://[::1]:") ||
		origin == "http://[::1]" ||
		isExtensionOrigin(origin)
}

func isAllowedHostHeader(rawHost, configuredAddr string) bool {
	h := strings.TrimSpace(rawHost)
	if h == "" {
		return false
	}
	if splitHost, _, err := net.SplitHostPort(h); err == nil {
		h = splitHost
	}
	h = strings.Trim(strings.ToLower(h), "[]")
	if h == "127.0.0.1" || h == "localhost" || h == "::1" {
		return true
	}
	if configuredAddr != "" {
		cfgHost := configuredAddr
		if sh, _, err := net.SplitHostPort(configuredAddr); err == nil && sh != "" {
			cfgHost = sh
		}
		cfgHost = strings.Trim(strings.ToLower(strings.TrimSpace(cfgHost)), "[]")
		if cfgHost != "" && cfgHost != "0.0.0.0" && cfgHost != "::" && h == cfgHost {
			return true
		}
	}
	return false
}

func (s *Server) withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAllowedHostHeader(r.Host, s.AllowedHost) {
			writeErr(w, http.StatusForbidden, "invalid host header (DNS rebinding blocked)")
			return
		}
		if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
			writeErr(w, http.StatusForbidden, "cross-site request blocked")
			return
		}
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if !isAllowedOrigin(origin) {
			writeErr(w, http.StatusForbidden, "cross-origin request blocked")
			return
		}
		if isExtensionOrigin(origin) {
			if r.Method != http.MethodOptions && r.URL.Path != "/api/v1/clip" && r.URL.Path != "/api/v1/meta" {
				writeErr(w, http.StatusForbidden, "browser extensions may only access clipper endpoints")
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Set("Vary", "Origin")
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; font-src 'self'; script-src 'self' 'unsafe-inline'; connect-src 'self'; object-src 'none'; base-uri 'self'")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	stats, err := s.Store.Stats()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	guards, _ := s.Store.ListGuardrails("", 20)
	projects, _ := s.Store.ProjectSummaries()
	s.mu.Lock()
	watcherOn := s.watcherActive
	lastCrawl := s.lastCrawledAt
	runs := s.autoCrawlRuns
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"vault":           s.vaultLabel(),
		"vault_path":      s.Config.Vault,
		"repos":           s.Config.Repos,
		"token_budget":    s.Config.TokenBudget,
		"watcher_active":  watcherOn,
		"last_crawled_at": lastCrawl,
		"auto_crawl_runs": runs,
		"stats":           stats,
		"guardrails":      guards,
		"projects":        projects,
	})
}

func (s *Server) vaultLabel() string {
	if name := strings.TrimSpace(s.Config.VaultName); name != "" {
		return name
	}
	return filepath.Base(s.Config.Vault)
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	ov, err := s.Store.BuildOverview(s.Config.Vault)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	handoffs := handoff.ReadLatestCheckpoints(s.WorkDir, s.Config.Vault)
	drift, _ := s.Store.ComputeDriftReport(s.Config.Repos, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"stats":        ov.Stats,
		"by_rel":       ov.ByRel,
		"projects":     ov.Projects,
		"layers":       ov.Layers,
		"tours":        ov.Tours,
		"top_hubs":     ov.TopHubs,
		"guardrails":   ov.Guardrails,
		"recent_files": ov.RecentFiles,
		"handoffs":     handoffs,
		"dirty_files":  drift.DirtyFiles,
		"broken_docs":  drift.BrokenSynapses,
	})
}

func (s *Server) handleGraph(w http.ResponseWriter, r *http.Request) {
	proj := strings.TrimSpace(r.URL.Query().Get("project"))
	focus := strings.TrimSpace(r.URL.Query().Get("focus"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if focus == "__drift__" {
		gp, _, err := s.Store.BuildDriftGraph(s.Config.Vault, s.Config.Repos, proj, limit)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, gp)
		return
	}
	var kinds []string
	if rawKinds := strings.TrimSpace(r.URL.Query().Get("kinds")); rawKinds != "" {
		kinds = strings.Split(rawKinds, ",")
	}
	gp, err := s.Store.BuildUnifiedGraph(s.Config.Vault, proj, focus, kinds, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, gp)
}

func (s *Server) handleDrift(w http.ResponseWriter, r *http.Request) {
	proj := strings.TrimSpace(r.URL.Query().Get("project"))
	rep, err := s.Store.ComputeDriftReport(s.Config.Repos, proj)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleListDirectives(w http.ResponseWriter, r *http.Request) {
	proj := strings.TrimSpace(r.URL.Query().Get("project"))
	dirs, err := s.Store.ListDirectives(proj)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"directives": dirs})
}

type directiveReq struct {
	Scope    string `json:"scope"`
	Category string `json:"category"`
	Title    string `json:"title"`
	Body     string `json:"body"`
}

func (s *Server) handleSaveDirective(w http.ResponseWriter, r *http.Request) {
	var req directiveReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	d, err := s.Store.SaveDirective(req.Scope, req.Category, req.Title, req.Body, "user")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "directive": d})
}

func (s *Server) handleDeleteDirective(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("id")), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "valid id query parameter is required")
		return
	}
	if err := s.Store.DeleteDirective(id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleInspectHarness(w http.ResponseWriter, r *http.Request) {
	dirs, _ := s.Store.ListDirectives("")
	projects, _ := s.Store.ProjectSummaries()
	rep := harness.InspectHarnesses(s.WorkDir, s.WorkDir, dirs, projects)
	writeJSON(w, http.StatusOK, rep)
}

type syncHarnessReq struct {
	TargetDir string `json:"target_dir"`
}

func (s *Server) handleSyncHarness(w http.ResponseWriter, r *http.Request) {
	var req syncHarnessReq
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&req)
	target := strings.TrimSpace(req.TargetDir)
	if target == "" {
		target = s.WorkDir
	} else {
		allowed := isWithinRoot(s.WorkDir, target) || isWithinRoot(s.Config.Vault, target)
		if !allowed {
			for _, repo := range s.Config.Repos {
				if isWithinRoot(repo, target) {
					allowed = true
					break
				}
			}
		}
		if !allowed {
			writeErr(w, http.StatusForbidden, "target_dir must be within configured workspace, vault, or repositories")
			return
		}
	}

	dirs, _ := s.Store.ListDirectives("")
	projects, _ := s.Store.ProjectSummaries()
	rep, err := harness.SyncWorkspace(s.WorkDir, target, dirs, projects)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleBoot(w http.ResponseWriter, r *http.Request) {
	proj := strings.TrimSpace(r.URL.Query().Get("project"))
	dirs, _ := s.Store.ListDirectives(proj)
	guards, _ := s.Store.ListGuardrails(proj, 10)
	handoffs := handoff.ReadLatestCheckpoints(s.WorkDir, s.Config.Vault)
	drift, _ := s.Store.ComputeDriftReport(s.Config.Repos, proj)
	writeJSON(w, http.StatusOK, map[string]any{
		"project":     proj,
		"directives":  dirs,
		"guardrails":  guards,
		"handoffs":    handoffs,
		"dirty_files": drift.DirtyFiles,
		"broken_docs": drift.BrokenSynapses,
	})
}

func (s *Server) handleBlueprint(w http.ResponseWriter, r *http.Request) {
	proj := strings.TrimSpace(r.URL.Query().Get("project"))
	layers, tours, err := s.Store.ListBlueprint(proj)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"project": proj,
		"layers":  layers,
		"tours":   tours,
	})
}

func (s *Server) handlePath(w http.ResponseWriter, r *http.Request) {
	from := strings.TrimSpace(r.URL.Query().Get("from"))
	to := strings.TrimSpace(r.URL.Query().Get("to"))
	if from == "" || to == "" {
		writeErr(w, http.StatusBadRequest, "missing from or to query parameter")
		return
	}
	pr, err := s.Store.FindNeuralPath(s.Config.Vault, from, to)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, pr)
}

func (s *Server) handleContextPacket(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	proj := strings.TrimSpace(r.URL.Query().Get("project"))
	budget, _ := strconv.Atoi(r.URL.Query().Get("budget"))
	if budget <= 0 {
		budget = s.Config.TokenBudget
	}
	if budget <= 0 {
		budget = 1500
	}
	if budget > 8000 {
		budget = 8000
	}
	pkt, err := s.Store.BuildContextPacket(q, proj, budget)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, pkt)
}

func (s *Server) handleTree(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListNotesTree(s.Config.Vault)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleGetNote(w http.ResponseWriter, r *http.Request) {
	sel := strings.TrimSpace(r.URL.Query().Get("id"))
	if sel == "" {
		writeErr(w, http.StatusBadRequest, "missing id parameter")
		return
	}
	det, err := s.Store.FindNote(s.Config.Vault, sel)
	if err != nil {
		writeErr(w, http.StatusNotFound, "note not found")
		return
	}
	if !isWithinRoot(s.Config.Vault, det.Path) {
		writeErr(w, http.StatusForbidden, "note path outside configured vault")
		return
	}
	raw, err := os.ReadFile(det.Path)
	if err != nil {
		writeErr(w, http.StatusNotFound, "unable to read note file")
		return
	}
	if strings.HasSuffix(strings.ToLower(det.Path), ".pdf") {
		det.Content = pdfextract.ExtractMarkdown(raw, det.Name)
	} else {
		det.Content = string(raw)
	}
	writeJSON(w, http.StatusOK, det)
}

type saveNoteReq struct {
	RelPath string `json:"rel_path"`
	Content string `json:"content"`
}

func (s *Server) handleSaveNote(w http.ResponseWriter, r *http.Request) {
	var req saveNoteReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024*1024)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	targetPath, cleanRel, err := safeVaultPath(s.Config.Vault, req.RelPath)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, statErr := os.Stat(targetPath); os.IsNotExist(statErr) {
		writeErr(w, http.StatusNotFound, "target note does not exist")
		return
	}
	if err := s.writeAndReindexNote(targetPath, cleanRel, req.Content); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	det, err := s.Store.FindNote(s.Config.Vault, "note:"+cleanRel)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "rel_path": cleanRel})
		return
	}
	det.Content = req.Content
	writeJSON(w, http.StatusOK, det)
}

func (s *Server) handleCreateNote(w http.ResponseWriter, r *http.Request) {
	var req saveNoteReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024*1024)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	rel := strings.TrimSpace(req.RelPath)
	if !strings.HasSuffix(strings.ToLower(rel), ".md") {
		rel += ".md"
	}
	targetPath, cleanRel, err := safeVaultPath(s.Config.Vault, rel)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, statErr := os.Stat(targetPath); statErr == nil {
		writeErr(w, http.StatusConflict, "note already exists")
		return
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	content := req.Content
	if strings.TrimSpace(content) == "" {
		title := strings.TrimSuffix(filepath.Base(cleanRel), ".md")
		content = fmt.Sprintf("---\ntitle: %s\nstatus: Active\n---\n\n# %s\n\n", title, title)
	}
	if err := s.writeAndReindexNote(targetPath, cleanRel, content); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	det, err := s.Store.FindNote(s.Config.Vault, "note:"+cleanRel)
	if err != nil {
		writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "rel_path": cleanRel})
		return
	}
	det.Content = content
	writeJSON(w, http.StatusCreated, det)
}

type moveNoteReq struct {
	FromRelPath string `json:"from_rel_path"`
	ToRelPath   string `json:"to_rel_path"`
}

func (s *Server) handleMoveNote(w http.ResponseWriter, r *http.Request) {
	var req moveNoteReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	srcAbs, _, err := safeVaultPath(s.Config.Vault, req.FromRelPath)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	toRel := strings.TrimSpace(req.ToRelPath)
	if !strings.HasSuffix(strings.ToLower(toRel), ".md") {
		toRel += ".md"
	}
	dstAbs, cleanDstRel, err := safeVaultPath(s.Config.Vault, toRel)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if srcAbs == dstAbs {
		writeErr(w, http.StatusBadRequest, "source and destination paths are identical")
		return
	}
	if _, statErr := os.Stat(srcAbs); os.IsNotExist(statErr) {
		writeErr(w, http.StatusNotFound, "source note does not exist")
		return
	}
	if _, statErr := os.Stat(dstAbs); statErr == nil {
		writeErr(w, http.StatusConflict, "destination note already exists")
		return
	}

	s.mu.Lock()
	if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
		s.mu.Unlock()
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := moveFileSafe(srcAbs, dstAbs); err != nil {
		s.mu.Unlock()
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.Store.DeleteFileIndex(srcAbs)
	_, _ = s.indexVault()
	_ = s.Store.ResolveEdges()
	s.lastCrawledAt = time.Now().UTC()
	s.mu.Unlock()

	det, err := s.Store.FindNote(s.Config.Vault, "note:"+cleanDstRel)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "rel_path": cleanDstRel})
		return
	}
	if raw, rerr := os.ReadFile(dstAbs); rerr == nil {
		det.Content = string(raw)
	}
	writeJSON(w, http.StatusOK, det)
}

func (s *Server) handleDeleteNote(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimSpace(r.URL.Query().Get("rel_path"))
	targetAbs, cleanRel, err := safeVaultPath(s.Config.Vault, rel)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, statErr := os.Stat(targetAbs); os.IsNotExist(statErr) {
		writeErr(w, http.StatusNotFound, "note not found")
		return
	}

	trashRoot := filepath.Join(s.WorkDir, ".axoloom", "trash")
	s.mu.Lock()
	if err := os.MkdirAll(trashRoot, 0o755); err != nil {
		s.mu.Unlock()
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	flatName := strings.ReplaceAll(cleanRel, "/", "__")
	trashDest := filepath.Join(trashRoot, fmt.Sprintf("%s_%s", time.Now().UTC().Format("20060102-150405"), flatName))
	if err := moveFileSafe(targetAbs, trashDest); err != nil {
		s.mu.Unlock()
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.Store.DeleteFileIndex(targetAbs)
	_ = s.Store.ResolveEdges()
	s.lastCrawledAt = time.Now().UTC()
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"deleted":    cleanRel,
		"trashed_to": trashDest,
	})
}

type clipReq struct {
	URL       string   `json:"url"`
	Title     string   `json:"title"`
	HTML      string   `json:"html"`
	Markdown  string   `json:"markdown"`
	Selection string   `json:"selection"`
	Folder    string   `json:"folder"`
	Project   string   `json:"project"`
	Tags      []string `json:"tags"`
}

func (s *Server) handleClip(w http.ResponseWriter, r *http.Request) {
	var req clipReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024*1024)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	var clipRes clipper.ClipResult
	switch {
	case strings.TrimSpace(req.Selection) != "":
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = "Clipped Selection"
		}
		clipRes = clipper.ClipResult{
			Title:     title,
			SourceURL: strings.TrimSpace(req.URL),
			Markdown:  strings.TrimSpace(req.Selection),
		}
	case strings.TrimSpace(req.Markdown) != "":
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = "Clipped Article"
		}
		clipRes = clipper.ClipResult{
			Title:     title,
			SourceURL: strings.TrimSpace(req.URL),
			Markdown:  strings.TrimSpace(req.Markdown),
		}
	case strings.TrimSpace(req.HTML) != "":
		clipRes = clipper.ConvertHTMLToMarkdown(req.HTML, strings.TrimSpace(req.URL))
		if strings.TrimSpace(req.Title) != "" {
			clipRes.Title = strings.TrimSpace(req.Title)
		}
	case strings.TrimSpace(req.URL) != "":
		fetched, err := clipper.FetchAndConvertURL(r.Context(), req.URL)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		if strings.TrimSpace(req.Title) != "" {
			fetched.Title = strings.TrimSpace(req.Title)
		}
		clipRes = fetched
	default:
		writeErr(w, http.StatusBadRequest, "provide url, html, markdown, or selection")
		return
	}

	folder := strings.Trim(strings.TrimSpace(req.Folder), "/")
	if folder == "" {
		folder = "Inbox"
	}
	fileName := clipper.SafeFilenameFromTitle(clipRes.Title)
	relCand := filepath.ToSlash(filepath.Join(folder, fileName))
	targetPath, cleanRel, err := safeVaultPath(s.Config.Vault, relCand)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	// Avoid overwriting an existing note with the same title
	baseNoExt := strings.TrimSuffix(cleanRel, ".md")
	for suffix := 2; suffix <= 50; suffix++ {
		if _, statErr := os.Stat(targetPath); os.IsNotExist(statErr) {
			break
		}
		candRel := fmt.Sprintf("%s %d.md", baseNoExt, suffix)
		if tp, cr, serr := safeVaultPath(s.Config.Vault, candRel); serr == nil {
			targetPath = tp
			cleanRel = cr
		}
	}

	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	fullMD := clipper.BuildVaultNoteMarkdown(clipRes, req.Project, req.Tags)
	if err := s.writeAndReindexNote(targetPath, cleanRel, fullMD); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	det, err := s.Store.FindNote(s.Config.Vault, "note:"+cleanRel)
	if err != nil {
		writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "rel_path": cleanRel, "title": clipRes.Title})
		return
	}
	det.Content = fullMD
	writeJSON(w, http.StatusCreated, det)
}

func moveFileSafe(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dst, raw, 0o644); err != nil {
		return err
	}
	return os.Remove(src)
}

func (s *Server) writeAndReindexNote(targetPath, cleanRel, content string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tmp := fmt.Sprintf("%s.tmp.%d", targetPath, os.Getpid())
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, targetPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_, _ = s.indexVault()
	s.lastCrawledAt = time.Now().UTC()
	return s.Store.ResolveEdges()
}

func (s *Server) indexVault() (int, error) {
	return indexer.IndexVaultWithOptions(s.Store, s.Config.Vault, indexer.VaultIndexOptions{
		Repos:          s.Config.Repos,
		ProjectAliases: s.Config.ProjectAliases,
	})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	proj := strings.TrimSpace(r.URL.Query().Get("project"))
	res, err := s.Store.QuickSearch(s.Config.Vault, q, proj)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGetCode(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimSpace(r.URL.Query().Get("path"))
	symbol := strings.TrimSpace(r.URL.Query().Get("symbol"))
	line, _ := strconv.Atoi(r.URL.Query().Get("line"))

	if p == "" {
		writeErr(w, http.StatusBadRequest, "missing path")
		return
	}
	allowed := false
	for _, repo := range s.Config.Repos {
		if isWithinRoot(repo, p) {
			allowed = true
			break
		}
	}
	if !allowed {
		writeErr(w, http.StatusForbidden, "path outside configured code repositories")
		return
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		writeErr(w, http.StatusNotFound, "source file not found")
		return
	}
	lines := strings.Split(string(raw), "\n")
	start := 1
	end := len(lines)
	if line > 0 {
		start = max(1, line-12)
		end = min(len(lines), line+48)
	} else if end > 120 {
		end = 120
	}
	snippet := strings.Join(lines[start-1:end], "\n")

	target := symbol
	if target == "" {
		target = filepath.Base(p)
	}
	projectScope := strings.TrimSpace(r.URL.Query().Get("project"))
	if projectScope == "" {
		for _, repo := range s.Config.Repos {
			if isWithinRoot(repo, p) {
				projectScope = filepath.Base(repo)
				break
			}
		}
	}
	blast, _ := s.Store.BlastRadiusScoped(target, projectScope)

	sum := sha256.Sum256(raw)
	writeJSON(w, http.StatusOK, map[string]any{
		"path":        p,
		"file_name":   filepath.Base(p),
		"line_start":  start,
		"line_end":    end,
		"total_lines": len(lines),
		"sha256":      hex.EncodeToString(sum[:8]),
		"snippet":     snippet,
		"blast":       blast,
	})
}

func (s *Server) mcpHandler() http.Handler {
	return &mcp.Server{
		Store:          s.Store,
		WorkDir:        s.WorkDir,
		Vault:          s.Config.Vault,
		Repos:          s.Config.Repos,
		ProjectAliases: s.Config.ProjectAliases,
		TokenBudget:    s.Config.TokenBudget,
		MemoryDir:      s.Config.MemoryDir,
		SkillsDirs:     s.Config.SkillsDirs,
	}
}

func (s *Server) handleReindex(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, _ = s.Store.PruneMissingFiles()
	vUpdated := 0
	if s.Config.Vault != "" {
		vUpdated, _ = s.indexVault()
	}
	cUpdated := 0
	for _, repo := range s.Config.Repos {
		n, _ := indexer.IndexCodeRepo(s.Store, repo)
		cUpdated += n
	}
	_ = s.Store.ResolveEdges()
	indexer.SynthesizeAllBlueprints(s.Store, s.Config.Repos)
	s.lastCrawledAt = time.Now().UTC()
	stats, _ := s.Store.Stats()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"vault_updated": vUpdated,
		"code_updated":  cUpdated,
		"stats":         stats,
	})
}

func safeVaultPath(vaultRoot, rel string) (string, string, error) {
	clean := filepath.Clean(strings.TrimPrefix(filepath.FromSlash(strings.TrimSpace(rel)), string(filepath.Separator)))
	if clean == "." || clean == "" || strings.HasPrefix(clean, "..") {
		return "", "", fmt.Errorf("invalid relative note path")
	}
	if !strings.HasSuffix(strings.ToLower(clean), ".md") {
		return "", "", fmt.Errorf("only .md notes are allowed")
	}
	absVault, err := filepath.Abs(vaultRoot)
	if err != nil {
		return "", "", err
	}
	full := filepath.Join(absVault, clean)
	if !isWithinRoot(absVault, full) {
		return "", "", fmt.Errorf("path escapes vault root")
	}
	return full, filepath.ToSlash(clean), nil
}

func isWithinRoot(root, candidate string) bool {
	absRoot, err1 := filepath.Abs(root)
	absCand, err2 := filepath.Abs(candidate)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(absRoot, absCand)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	realRoot, rerr := filepath.EvalSymlinks(absRoot)
	if rerr != nil {
		realRoot = absRoot
	}
	// Resolve deepest existing path component to prevent symlink escapes
	probe := absCand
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
