package webui

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/r17v/axoloom/internal/canvas"
	"github.com/r17v/axoloom/internal/gitops"
	"github.com/r17v/axoloom/internal/indexer"
	"github.com/r17v/axoloom/internal/store"
	"github.com/r17v/axoloom/internal/templates"
)

func safeVaultExtPath(vaultRoot, rel, ext string) (string, string, error) {
	clean := filepath.Clean(strings.TrimPrefix(filepath.FromSlash(strings.TrimSpace(rel)), string(filepath.Separator)))
	if clean == "." || clean == "" || strings.HasPrefix(clean, "..") {
		return "", "", fmt.Errorf("invalid relative path")
	}
	if !strings.HasSuffix(strings.ToLower(clean), ext) {
		clean += ext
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

// 1. Templates API
func (s *Server) handleListTemplates(w http.ResponseWriter, r *http.Request) {
	list := templates.ListTemplates(s.Config.Vault)
	writeJSON(w, http.StatusOK, map[string]any{"templates": list})
}

type renderTemplateReq struct {
	TemplateID string `json:"template_id"`
	Title      string `json:"title"`
	Project    string `json:"project"`
}

func (s *Server) handleRenderTemplate(w http.ResponseWriter, r *http.Request) {
	var req renderTemplateReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	for _, t := range templates.ListTemplates(s.Config.Vault) {
		if t.ID == req.TemplateID {
			rendered := templates.Render(t.Content, req.Title, req.Project)
			writeJSON(w, http.StatusOK, map[string]any{
				"id":       t.ID,
				"name":     t.Name,
				"markdown": rendered,
			})
			return
		}
	}
	writeErr(w, http.StatusNotFound, "template not found")
}

// 2. Bases (.base) & Live Vault Database API
func (s *Server) handleGetBases(w http.ResponseWriter, r *http.Request) {
	proj := strings.TrimSpace(r.URL.Query().Get("project"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	payload, err := s.Store.BuildVaultBasePayload(s.Config.Vault, proj, status, q)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

type createBaseReq struct {
	RelPath string `json:"rel_path"`
	Project string `json:"project"`
	Status  string `json:"status"`
}

func (s *Server) handleCreateBaseFile(w http.ResponseWriter, r *http.Request) {
	var req createBaseReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	full, cleanRel, err := safeVaultExtPath(s.Config.Vault, req.RelPath, ".base")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	viewTitle := strings.TrimSuffix(filepath.Base(cleanRel), ".base")
	yamlContent := store.BuildStandardBaseYAML(viewTitle, req.Project, req.Status)
	if err := s.writeAndReindexNote(full, cleanRel, yamlContent); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":       true,
		"rel_path": cleanRel,
		"content":  yamlContent,
	})
}

type updateNoteStatusReq struct {
	RelPath string `json:"rel_path"`
	Status  string `json:"status"`
}

func (s *Server) handleUpdateNoteStatus(w http.ResponseWriter, r *http.Request) {
	var req updateNoteStatusReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	full, cleanRel, err := safeVaultPath(s.Config.Vault, req.RelPath)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		writeErr(w, http.StatusNotFound, "note not found")
		return
	}
	updatedMD := store.UpdateMarkdownFrontmatterStatus(string(raw), req.Status)
	if err := s.writeAndReindexNote(full, cleanRel, updatedMD); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "rel_path": cleanRel, "status": req.Status})
}

// 3. JSON Canvas 1.0 (.canvas) Visual Whiteboard API
func (s *Server) handleListCanvases(w http.ResponseWriter, r *http.Request) {
	boards, err := canvas.ListBoards(s.Config.Vault)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"boards": boards})
}

func (s *Server) handleGetCanvas(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimSpace(r.URL.Query().Get("rel_path"))
	full, cleanRel, err := safeVaultExtPath(s.Config.Vault, rel, ".canvas")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		writeErr(w, http.StatusNotFound, "canvas file not found")
		return
	}
	var b canvas.Board
	if err := json.Unmarshal(raw, &b); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid canvas JSON")
		return
	}
	norm, _ := canvas.ValidateAndNormalize(b)
	writeJSON(w, http.StatusOK, map[string]any{
		"rel_path": cleanRel,
		"name":     strings.TrimSuffix(filepath.Base(cleanRel), ".canvas"),
		"board":    norm,
	})
}

type createCanvasReq struct {
	RelPath string `json:"rel_path"`
	Project string `json:"project"`
}

func (s *Server) handleCreateCanvas(w http.ResponseWriter, r *http.Request) {
	var req createCanvasReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	full, cleanRel, err := safeVaultExtPath(s.Config.Vault, req.RelPath, ".canvas")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, statErr := os.Stat(full); statErr == nil {
		writeErr(w, http.StatusConflict, "canvas file already exists")
		return
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	title := strings.TrimSuffix(filepath.Base(cleanRel), ".canvas")
	board := canvas.DefaultStarterBoard(title, req.Project)
	encoded, err := canvas.EncodeBoard(board)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.writeAndReindexNote(full, cleanRel, string(encoded)); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"rel_path": cleanRel,
		"name":     title,
		"board":    board,
	})
}

type saveCanvasReq struct {
	RelPath string       `json:"rel_path"`
	Board   canvas.Board `json:"board"`
}

func (s *Server) handleSaveCanvas(w http.ResponseWriter, r *http.Request) {
	var req saveCanvasReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024*1024)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	full, cleanRel, err := safeVaultExtPath(s.Config.Vault, req.RelPath, ".canvas")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	encoded, err := canvas.EncodeBoard(req.Board)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.writeAndReindexNote(full, cleanRel, string(encoded)); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var saved canvas.Board
	_ = json.Unmarshal(encoded, &saved)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"rel_path": cleanRel,
		"board":    saved,
	})
}

// 4. Git Source Control API (Inspect, Unified Diff, Safe Vault Commit, Fast-Forward Pull)
func (s *Server) resolveGitRepo(repoID string) (string, bool, error) {
	states := gitops.InspectAll(s.Config.Vault, s.Config.Repos)
	for i := range states {
		if states[i].ID == "vault" {
			states[i].Name = s.vaultLabel()
		}
	}
	for _, st := range states {
		if st.ID == repoID || strings.EqualFold(st.Name, repoID) {
			return st.Root, st.Kind == "vault", nil
		}
	}
	return "", false, fmt.Errorf("repository %q not found", repoID)
}

func (s *Server) handleGitStatus(w http.ResponseWriter, r *http.Request) {
	states := gitops.InspectAll(s.Config.Vault, s.Config.Repos)
	for i := range states {
		if states[i].ID == "vault" {
			states[i].Name = s.vaultLabel()
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"repos": states})
}

func (s *Server) handleGitDiff(w http.ResponseWriter, r *http.Request) {
	repoID := strings.TrimSpace(r.URL.Query().Get("repo_id"))
	relPath := strings.TrimSpace(r.URL.Query().Get("rel_path"))
	root, _, err := s.resolveGitRepo(repoID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	diffText, err := gitops.ReadDiff(root, relPath)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	impact, _ := s.Store.BlastRadius(relPath)
	writeJSON(w, http.StatusOK, map[string]any{
		"repo_id":  repoID,
		"rel_path": relPath,
		"diff":     diffText,
		"impact":   impact,
	})
}

type gitCommitReq struct {
	Message string `json:"message"`
}

func (s *Server) handleGitCommitVault(w http.ResponseWriter, r *http.Request) {
	var req gitCommitReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	s.mu.Lock()
	out, err := gitops.CommitVaultDocs(s.Config.Vault, req.Message)
	if err == nil {
		_, _ = indexer.IndexVault(s.Store, s.Config.Vault)
		_ = s.Store.ResolveEdges()
		s.lastCrawledAt = time.Now().UTC()
	}
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "output": out})
}

type gitPullReq struct {
	RepoID string `json:"repo_id"`
}

func (s *Server) handleGitPull(w http.ResponseWriter, r *http.Request) {
	var req gitPullReq
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req)
	repoID := strings.TrimSpace(req.RepoID)
	if repoID == "" {
		repoID = "vault"
	}
	root, _, err := s.resolveGitRepo(repoID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	out, err := gitops.PullFastForward(root)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.mu.Lock()
	_, _ = indexer.IndexVault(s.Store, s.Config.Vault)
	_ = s.Store.ResolveEdges()
	s.lastCrawledAt = time.Now().UTC()
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "output": out})
}

// 5. Reader Inline Autocomplete ([[WikiLinks]] & `CodeSymbols`) and Paste Image Assets
func (s *Server) handleAutocomplete(w http.ResponseWriter, r *http.Request) {
	mode := strings.TrimSpace(r.URL.Query().Get("mode"))
	if mode != "note" {
		mode = "code"
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	proj := strings.TrimSpace(r.URL.Query().Get("project"))
	items := s.Store.SuggestAutocomplete(mode, q, proj, 8)
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func detectSafeImageExt(data []byte) (string, string, bool) {
	switch {
	case len(data) >= 8 && bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return ".png", "image/png", true
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return ".jpg", "image/jpeg", true
	case len(data) >= 12 && bytes.HasPrefix(data, []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return ".webp", "image/webp", true
	case len(data) >= 6 && (bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a"))):
		return ".gif", "image/gif", true
	default:
		return "", "", false
	}
}

func (s *Server) handleUploadAsset(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 10*1024*1024))
	if err != nil || len(raw) == 0 {
		writeErr(w, http.StatusBadRequest, "empty or oversized image payload (max 10 MB)")
		return
	}
	ext, mimeType, ok := detectSafeImageExt(raw)
	if !ok {
		writeErr(w, http.StatusBadRequest, "only PNG, JPEG, WEBP, or GIF images are allowed")
		return
	}
	var rnd [4]byte
	_, _ = rand.Read(rnd[:])
	fileName := fmt.Sprintf("paste-%s-%s%s", time.Now().Format("20060102-150405"), hex.EncodeToString(rnd[:]), ext)
	relAsset := filepath.ToSlash(filepath.Join("Assets", fileName))

	absVault, err := filepath.Abs(s.Config.Vault)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	full := filepath.Join(absVault, "Assets", fileName)
	if !isWithinRoot(absVault, full) {
		writeErr(w, http.StatusForbidden, "asset path escapes vault")
		return
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.WriteFile(full, raw, 0o644); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":        true,
		"rel_path":  relAsset,
		"mime_type": mimeType,
		"markdown":  fmt.Sprintf("![Screenshot](%s)", relAsset),
	})
}

func (s *Server) handleServeAsset(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimSpace(r.URL.Query().Get("path"))
	clean := filepath.Clean(strings.TrimPrefix(filepath.FromSlash(rel), string(filepath.Separator)))
	if clean == "." || clean == "" || strings.HasPrefix(clean, "..") {
		writeErr(w, http.StatusBadRequest, "invalid asset path")
		return
	}
	absVault, err := filepath.Abs(s.Config.Vault)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	full := filepath.Join(absVault, clean)
	if !isWithinRoot(absVault, full) {
		writeErr(w, http.StatusForbidden, "asset path outside vault")
		return
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		// Fallback search by filename inside Assets/ for embedded ![[image.png]] wiki-asset syntax
		alt := filepath.Join(absVault, "Assets", filepath.Base(clean))
		if isWithinRoot(absVault, alt) {
			raw, err = os.ReadFile(alt)
		}
		if err != nil {
			writeErr(w, http.StatusNotFound, "asset not found")
			return
		}
	}
	_, mimeType, ok := detectSafeImageExt(raw)
	if !ok {
		writeErr(w, http.StatusForbidden, "unsupported asset file type")
		return
	}
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}
