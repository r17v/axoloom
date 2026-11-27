package webui_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r17v/axoloom/internal/indexer"
	"github.com/r17v/axoloom/internal/packs"
	"github.com/r17v/axoloom/internal/store"
	"github.com/r17v/axoloom/internal/webui"
)

func TestWorkspaceUIAndSecurityBoundaries(t *testing.T) {
	ws := t.TempDir()
	vaultDir := filepath.Join(ws, "vault")
	repoDir := filepath.Join(ws, "service")
	secretOutside := filepath.Join(ws, "outside-secret.txt")
	if err := os.WriteFile(secretOutside, []byte("TOP_SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(vaultDir, "arch"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(vaultDir, "arch", "Auth.md"), []byte("# Auth Architecture\n\nUses `VerifyToken` and links to [[Session Guide]].\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vaultDir, "arch", "Session Guide.md"), []byte("# Session Guide\n\nBacklinks to [[Auth Architecture]].\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "auth.go"), []byte("package service\n\nfunc VerifyToken(tok string) bool {\n\t_ = \"SELECT id FROM sessions WHERE token = ?\"\n\treturn tok != \"\"\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "schema.sql"), []byte("CREATE TABLE sessions (id TEXT PRIMARY KEY, token TEXT);\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(filepath.Join(ws, ".axoloom", "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_, _ = indexer.IndexVault(st, vaultDir)
	_, _ = indexer.IndexCodeRepo(st, repoDir)
	_ = st.ResolveEdges()
	indexer.SynthesizeAllBlueprints(st, []string{repoDir})

	srv := &webui.Server{
		Store:   st,
		WorkDir: ws,
		Config: packs.Config{
			Vault:       vaultDir,
			Repos:       []string{repoDir},
			TokenBudget: 1500,
		},
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Static index.html + strict security headers
	res, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET / status = %d", res.StatusCode)
	}
	if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
		t.Fatalf("missing strict CSP header: %q", csp)
	}

	// 2. Fetch note detail & verify woven code symbol + backlinks
	nres, err := http.Get(ts.URL + "/api/v1/note?id=" + url.QueryEscape("Auth Architecture"))
	if err != nil {
		t.Fatal(err)
	}
	defer nres.Body.Close()
	var det store.NoteDetail
	if err := json.NewDecoder(nres.Body).Decode(&det); err != nil {
		t.Fatal(err)
	}
	if len(det.CodeSymbols) == 0 || det.CodeSymbols[0].Name != "VerifyToken" {
		t.Fatalf("expected woven VerifyToken code symbol, got %+v", det.CodeSymbols)
	}
	if len(det.Backlinks) == 0 {
		t.Fatalf("expected incoming backlink from Session Guide, got %+v", det.Backlinks)
	}

	// 3. Path traversal attempts on POST /api/v1/note and GET /api/v1/code MUST be rejected
	badCreate, _ := json.Marshal(map[string]string{
		"rel_path": "../escaped.md",
		"content":  "# Escape",
	})
	pres, err := http.Post(ts.URL+"/api/v1/note", "application/json", bytes.NewReader(badCreate))
	if err != nil {
		t.Fatal(err)
	}
	pres.Body.Close()
	if pres.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on path traversal note creation, got %d", pres.StatusCode)
	}

	cres, err := http.Get(ts.URL + "/api/v1/code?path=" + url.QueryEscape(secretOutside))
	if err != nil {
		t.Fatal(err)
	}
	cres.Body.Close()
	if cres.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 reading file outside configured repos, got %d", cres.StatusCode)
	}

	// 4. Create & update valid note, then verify live FTS5 search finds it immediately
	goodCreate, _ := json.Marshal(map[string]string{
		"rel_path": "arch/Rate Limiter.md",
		"content":  "# Rate Limiter\n\nToken bucket implementation referencing `VerifyToken`.\n",
	})
	cres2, err := http.Post(ts.URL+"/api/v1/note", "application/json", bytes.NewReader(goodCreate))
	if err != nil {
		t.Fatal(err)
	}
	cres2.Body.Close()
	if cres2.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating note, got %d", cres2.StatusCode)
	}

	sres, err := http.Get(ts.URL + "/api/v1/search?q=bucket")
	if err != nil {
		t.Fatal(err)
	}
	defer sres.Body.Close()
	var sr store.SearchResults
	if err := json.NewDecoder(sres.Body).Decode(&sr); err != nil {
		t.Fatal(err)
	}
	if len(sr.Notes) == 0 || sr.Notes[0].Title != "Rate Limiter" {
		t.Fatalf("expected live search hit for Rate Limiter, got %+v", sr.Notes)
	}

	// 5. Verify Unified Graph, Overview, and Agentic Context Packet endpoints
	gres, err := http.Get(ts.URL + "/api/v1/graph?focus=" + url.QueryEscape("Auth Architecture"))
	if err != nil {
		t.Fatal(err)
	}
	defer gres.Body.Close()
	var gp store.GraphPayload
	if err := json.NewDecoder(gres.Body).Decode(&gp); err != nil {
		t.Fatal(err)
	}
	if len(gp.Nodes) < 2 || len(gp.Edges) < 1 {
		t.Fatalf("expected connected ego-graph for Auth Architecture, got nodes=%d edges=%d", len(gp.Nodes), len(gp.Edges))
	}

	ores, err := http.Get(ts.URL + "/api/v1/overview")
	if err != nil {
		t.Fatal(err)
	}
	defer ores.Body.Close()
	var ov store.OverviewPayload
	if err := json.NewDecoder(ores.Body).Decode(&ov); err != nil {
		t.Fatal(err)
	}
	if ov.Stats.Notes < 3 || len(ov.Projects) == 0 {
		t.Fatalf("expected overview stats and project summaries, got %+v", ov)
	}

	pkres, err := http.Get(ts.URL + "/api/v1/context-packet?q=VerifyToken&budget=1200")
	if err != nil {
		t.Fatal(err)
	}
	defer pkres.Body.Close()
	var pkt store.ContextPacket
	if err := json.NewDecoder(pkres.Body).Decode(&pkt); err != nil {
		t.Fatal(err)
	}
	if pkt.EstimatedTokens <= 0 || pkt.EstimatedTokens > 1200 || len(pkt.CodeSymbols) == 0 {
		t.Fatalf("expected budgeted context packet with VerifyToken, got %+v", pkt)
	}

	// 6. Verify 5-Layer Cortical Blueprint (/api/v1/blueprint) & Multi-Hop Neural Path-Finder (/api/v1/path)
	bpres, err := http.Get(ts.URL + "/api/v1/blueprint")
	if err != nil {
		t.Fatal(err)
	}
	defer bpres.Body.Close()
	var bpPayload struct {
		Layers []store.LayerRecord `json:"layers"`
		Tours  []store.TourStep    `json:"tours"`
	}
	if err := json.NewDecoder(bpres.Body).Decode(&bpPayload); err != nil {
		t.Fatal(err)
	}
	if len(bpPayload.Layers) == 0 || len(bpPayload.Tours) == 0 {
		t.Fatalf("expected pure-Go cortical layers and walkthroughs synthesized, got %+v", bpPayload)
	}

	pres2, err := http.Get(ts.URL + "/api/v1/path?from=" + url.QueryEscape("Session Guide") + "&to=" + url.QueryEscape("sessions"))
	if err != nil {
		t.Fatal(err)
	}
	defer pres2.Body.Close()
	var pathOut store.PathResult
	if err := json.NewDecoder(pres2.Body).Decode(&pathOut); err != nil {
		t.Fatal(err)
	}
	if !pathOut.Found || pathOut.Hops < 2 {
		t.Fatalf("expected multi-hop neural pathway Session Guide -> Auth Architecture -> VerifyToken -> sessions, got %+v", pathOut)
	}

	// 7. Verify Directives (Remember), Universal Harness Sync Boundary, and Drift Radar
	newDirBody, _ := json.Marshal(map[string]string{
		"scope":    "service",
		"category": "security",
		"title":    "Require Rotated Session Keys",
		"body":     "All session tokens must be rotated every 24h.",
	})
	dpost, err := http.Post(ts.URL+"/api/v1/directives", "application/json", bytes.NewReader(newDirBody))
	if err != nil {
		t.Fatal(err)
	}
	dpost.Body.Close()
	if dpost.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/directives status = %d", dpost.StatusCode)
	}

	pkres2, err := http.Get(ts.URL + "/api/v1/context-packet?q=VerifyToken&project=service&budget=1500")
	if err != nil {
		t.Fatal(err)
	}
	defer pkres2.Body.Close()
	var pkt2 store.ContextPacket
	if err := json.NewDecoder(pkres2.Body).Decode(&pkt2); err != nil {
		t.Fatal(err)
	}
	if len(pkt2.Directives) == 0 {
		t.Fatalf("expected standing directives injected into context packet, got %+v", pkt2)
	}

	badSync, _ := json.Marshal(map[string]string{"target_dir": filepath.Dir(ws)})
	hsBad, err := http.Post(ts.URL+"/api/v1/harness/sync", "application/json", bytes.NewReader(badSync))
	if err != nil {
		t.Fatal(err)
	}
	hsBad.Body.Close()
	if hsBad.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 syncing harness outside workspace, got %d", hsBad.StatusCode)
	}

	okSync, _ := json.Marshal(map[string]string{"target_dir": ws})
	hsOK, err := http.Post(ts.URL+"/api/v1/harness/sync", "application/json", bytes.NewReader(okSync))
	if err != nil {
		t.Fatal(err)
	}
	hsOK.Body.Close()
	if hsOK.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 syncing harness inside workspace, got %d", hsOK.StatusCode)
	}
	if _, statErr := os.Stat(filepath.Join(ws, "AGENTS.md")); statErr != nil {
		t.Fatalf("expected AGENTS.md generated in workspace: %v", statErr)
	}

	// Create note with broken file ref and verify drift radar catches it
	staleNote, _ := json.Marshal(map[string]string{
		"rel_path": "arch/LegacySpec.md",
		"content":  "# Legacy Spec\n\nCalls `internal/legacy/deleted_handler.go`.\n",
	})
	snc, err := http.Post(ts.URL+"/api/v1/note", "application/json", bytes.NewReader(staleNote))
	if err != nil {
		t.Fatal(err)
	}
	snc.Body.Close()

	drRes, err := http.Get(ts.URL + "/api/v1/drift")
	if err != nil {
		t.Fatal(err)
	}
	defer drRes.Body.Close()
	var drOut store.DriftReport
	if err := json.NewDecoder(drRes.Body).Decode(&drOut); err != nil {
		t.Fatal(err)
	}
	if len(drOut.BrokenSynapses) == 0 {
		t.Fatalf("expected broken doc-to-code synapse detected, got %+v", drOut)
	}

	// 8. Verify Web Clipper (POST /api/v1/clip), Move/Rename (PATCH), Soft-Trash Delete (DELETE), and Extension CORS Gate
	evilReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/clip", strings.NewReader(`{"title":"X","markdown":"Y"}`))
	evilReq.Header.Set("Origin", "https://evil-site.example")
	evilRes, err := http.DefaultClient.Do(evilReq)
	if err != nil {
		t.Fatal(err)
	}
	evilRes.Body.Close()
	if evilRes.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 blocking untrusted web Origin, got %d", evilRes.StatusCode)
	}

	extClipBody, _ := json.Marshal(map[string]any{
		"url":     "https://docs.example.org/zero-trust",
		"title":   "Zero Trust Gateway Guide",
		"html":    "<article><h2>Token Binding</h2><p>Calls <code>VerifyToken</code> on ingress.</p></article>",
		"folder":  "Inbox",
		"project": "service",
	})
	extReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/clip", bytes.NewReader(extClipBody))
	extReq.Header.Set("Origin", "chrome-extension://abcdefghijklmnopabcdefghijklmnop")
	extReq.Header.Set("Content-Type", "application/json")
	extRes, err := http.DefaultClient.Do(extReq)
	if err != nil {
		t.Fatal(err)
	}
	var clippedDet store.NoteDetail
	_ = json.NewDecoder(extRes.Body).Decode(&clippedDet)
	extRes.Body.Close()
	if extRes.StatusCode != http.StatusCreated || extRes.Header.Get("Access-Control-Allow-Origin") == "" {
		t.Fatalf("expected 201 + extension CORS header on clip, got status=%d hdr=%q", extRes.StatusCode, extRes.Header.Get("Access-Control-Allow-Origin"))
	}
	if len(clippedDet.CodeSymbols) == 0 || clippedDet.CodeSymbols[0].Name != "VerifyToken" {
		t.Fatalf("expected clipped web article immediately woven to VerifyToken AST symbol, got %+v", clippedDet)
	}

	// Move clipped note from Inbox/ to arch/
	mvBody, _ := json.Marshal(map[string]string{
		"from_rel_path": clippedDet.RelPath,
		"to_rel_path":   "arch/Zero Trust Gateway Guide.md",
	})
	mvReq, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/v1/note", bytes.NewReader(mvBody))
	mvReq.Header.Set("Content-Type", "application/json")
	mvRes, err := http.DefaultClient.Do(mvReq)
	if err != nil {
		t.Fatal(err)
	}
	mvRes.Body.Close()
	if mvRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 moving note, got %d", mvRes.StatusCode)
	}

	// Soft-Trash delete the moved note and confirm trash backup exists
	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/note?rel_path="+url.QueryEscape("arch/Zero Trust Gateway Guide.md"), nil)
	delRes, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatal(err)
	}
	var delOut struct {
		OK        bool   `json:"ok"`
		TrashedTo string `json:"trashed_to"`
	}
	_ = json.NewDecoder(delRes.Body).Decode(&delOut)
	delRes.Body.Close()
	if delRes.StatusCode != http.StatusOK || !delOut.OK {
		t.Fatalf("expected 200 soft-deleting note, got %d %+v", delRes.StatusCode, delOut)
	}
	if _, statErr := os.Stat(delOut.TrashedTo); statErr != nil {
		t.Fatalf("expected soft-deleted note preserved in trash %s: %v", delOut.TrashedTo, statErr)
	}

	// 9. Verify Smart Templates, JSON Canvas 1.0 (.canvas -> AST Weave), Bases (.base + Status Kanban), and Git Source Control
	tplRes, err := http.Get(ts.URL + "/api/v1/templates")
	if err != nil {
		t.Fatal(err)
	}
	var tplList struct {
		Templates []struct {
			ID string `json:"id"`
		} `json:"templates"`
	}
	_ = json.NewDecoder(tplRes.Body).Decode(&tplList)
	tplRes.Body.Close()
	if tplRes.StatusCode != http.StatusOK || len(tplList.Templates) < 5 {
		t.Fatalf("expected >=5 built-in templates, got status=%d count=%d", tplRes.StatusCode, len(tplList.Templates))
	}

	renBody, _ := json.Marshal(map[string]string{
		"template_id": "feature-spec",
		"title":       "Token Gateway",
		"project":     "service",
	})
	renRes, err := http.Post(ts.URL+"/api/v1/templates/render", "application/json", bytes.NewReader(renBody))
	if err != nil {
		t.Fatal(err)
	}
	var renOut struct {
		Markdown string `json:"markdown"`
	}
	_ = json.NewDecoder(renRes.Body).Decode(&renOut)
	renRes.Body.Close()
	if renRes.StatusCode != http.StatusOK || !strings.Contains(renOut.Markdown, `project: "service"`) || !strings.Contains(renOut.Markdown, "Token Gateway") {
		t.Fatalf("expected rendered template with project & title variables expanded, got %q", renOut.Markdown)
	}

	// Create JSON Canvas (.canvas), add card referencing `VerifyToken`, save, and prove FTS5 + Connectome AST weave!
	cvCreate, _ := json.Marshal(map[string]string{
		"rel_path": "Canvases/Auth Architecture.canvas",
		"project":  "service",
	})
	cvRes, err := http.Post(ts.URL+"/api/v1/canvas", "application/json", bytes.NewReader(cvCreate))
	if err != nil {
		t.Fatal(err)
	}
	cvRes.Body.Close()
	if cvRes.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating .canvas board, got %d", cvRes.StatusCode)
	}

	cvSave, _ := json.Marshal(map[string]any{
		"rel_path": "Canvases/Auth Architecture.canvas",
		"board": map[string]any{
			"nodes": []map[string]any{
				{
					"id":     "a1b2c3d4e5f60718",
					"type":   "text",
					"x":      80,
					"y":      100,
					"width":  260,
					"height": 160,
					"color":  "4",
					"text":   "## Ingress Gate\n\nValidates JWT using `VerifyToken` before routing.",
				},
			},
			"edges": []any{},
		},
	})
	cvPutReq, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/canvas", bytes.NewReader(cvSave))
	cvPutReq.Header.Set("Content-Type", "application/json")
	cvPutRes, err := http.DefaultClient.Do(cvPutReq)
	if err != nil {
		t.Fatal(err)
	}
	cvPutRes.Body.Close()
	if cvPutRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 saving .canvas board, got %d", cvPutRes.StatusCode)
	}

	// Update status via PATCH /api/v1/bases/status, save .base file via POST /api/v1/bases, and query GET /api/v1/bases
	stPatch, _ := json.Marshal(map[string]string{
		"rel_path": "arch/Auth.md",
		"status":   "In Progress",
	})
	stReq, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/v1/bases/status", bytes.NewReader(stPatch))
	stReq.Header.Set("Content-Type", "application/json")
	stRes, err := http.DefaultClient.Do(stReq)
	if err != nil {
		t.Fatal(err)
	}
	stRes.Body.Close()
	if stRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 updating note status in Bases, got %d", stRes.StatusCode)
	}

	baseCreate, _ := json.Marshal(map[string]string{
		"rel_path": "Bases/Service Tracker.base",
		"project":  "service",
	})
	bcRes, err := http.Post(ts.URL+"/api/v1/bases", "application/json", bytes.NewReader(baseCreate))
	if err != nil {
		t.Fatal(err)
	}
	bcRes.Body.Close()
	if bcRes.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 saving .base YAML file, got %d", bcRes.StatusCode)
	}

	basesGet, err := http.Get(ts.URL + "/api/v1/bases")
	if err != nil {
		t.Fatal(err)
	}
	var basePayload store.BasePayload
	_ = json.NewDecoder(basesGet.Body).Decode(&basePayload)
	basesGet.Body.Close()
	foundCanvasWoven := false
	foundStatusUpdated := false
	for _, row := range basePayload.Rows {
		if row.Kind == "canvas" && row.Name == "Auth Architecture" && row.CodeLinks >= 1 {
			foundCanvasWoven = true
		}
		if row.RelPath == "arch/Auth.md" && row.Status == "In Progress" {
			foundStatusUpdated = true
		}
	}
	if !foundCanvasWoven {
		t.Fatalf("expected Auth Architecture .canvas indexed into Bases with live AST CodeLinks>=1, got %+v", basePayload.Rows)
	}
	if !foundStatusUpdated {
		t.Fatalf("expected arch/Auth.md status updated to In Progress, got %+v", basePayload.Rows)
	}

	gitRes, err := http.Get(ts.URL + "/api/v1/git/status")
	if err != nil {
		t.Fatal(err)
	}
	gitRes.Body.Close()
	if gitRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/v1/git/status, got %d", gitRes.StatusCode)
	}

	// 10. Verify Zero False-Positive Drift Radar, Autocomplete API, and Safe Image Paste Asset API
	externalSkillNote, _ := json.Marshal(map[string]string{
		"rel_path": "skills/External Tool Guide.md",
		"content":  "# External Tool Guide\n\nMentions bare `.py` extension and third-party `imgdiff.py` helper.\n",
	})
	esRes, err := http.Post(ts.URL+"/api/v1/note", "application/json", bytes.NewReader(externalSkillNote))
	if err != nil {
		t.Fatal(err)
	}
	esRes.Body.Close()

	drRes2, err := http.Get(ts.URL + "/api/v1/drift")
	if err != nil {
		t.Fatal(err)
	}
	var drOut2 store.DriftReport
	_ = json.NewDecoder(drRes2.Body).Decode(&drOut2)
	drRes2.Body.Close()
	for _, bs := range drOut2.BrokenSynapses {
		if bs.Missing == ".py" || bs.Missing == "imgdiff.py" {
			t.Fatalf("unexpected false-positive drift synapse on external skill note: %+v", bs)
		}
	}

	acRes, err := http.Get(ts.URL + "/api/v1/autocomplete?mode=code&q=Verify")
	if err != nil {
		t.Fatal(err)
	}
	var acOut struct {
		Items []store.AutocompleteItem `json:"items"`
	}
	_ = json.NewDecoder(acRes.Body).Decode(&acOut)
	acRes.Body.Close()
	if len(acOut.Items) == 0 || acOut.Items[0].Value != "VerifyToken" {
		t.Fatalf("expected autocomplete to suggest VerifyToken, got %+v", acOut.Items)
	}

	// Reject non-image payload on POST /api/v1/assets, accept valid 1x1 PNG
	badAsset, err := http.Post(ts.URL+"/api/v1/assets", "application/octet-stream", strings.NewReader("not-an-image"))
	if err != nil {
		t.Fatal(err)
	}
	badAsset.Body.Close()
	if badAsset.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting non-image asset upload, got %d", badAsset.StatusCode)
	}

	png1x1 := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89,
	}
	okAsset, err := http.Post(ts.URL+"/api/v1/assets", "image/png", bytes.NewReader(png1x1))
	if err != nil {
		t.Fatal(err)
	}
	var assetOut struct {
		OK      bool   `json:"ok"`
		RelPath string `json:"rel_path"`
	}
	_ = json.NewDecoder(okAsset.Body).Decode(&assetOut)
	okAsset.Body.Close()
	if okAsset.StatusCode != http.StatusCreated || !assetOut.OK {
		t.Fatalf("expected 201 uploading valid PNG asset, got %d %+v", okAsset.StatusCode, assetOut)
	}

	serveAsset, err := http.Get(ts.URL + "/api/v1/assets?path=" + url.QueryEscape(assetOut.RelPath))
	if err != nil {
		t.Fatal(err)
	}
	serveAsset.Body.Close()
	if serveAsset.StatusCode != http.StatusOK || serveAsset.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("expected 200 image/png serving vault asset, got %d %q", serveAsset.StatusCode, serveAsset.Header.Get("Content-Type"))
	}

	// 11. Security Boundary Tests: DNS Rebinding, Cross-Site CSRF, Extension Isolation & Symlink Escape
	rebindReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/meta", nil)
	rebindReq.Host = "rebind.attacker.invalid:7470"
	rebindRes, err := http.DefaultClient.Do(rebindReq)
	if err != nil {
		t.Fatal(err)
	}
	rebindRes.Body.Close()
	if rebindRes.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 blocking DNS rebinding Host header, got %d", rebindRes.StatusCode)
	}

	csrfReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/note", bytes.NewReader(externalSkillNote))
	csrfReq.Header.Set("Sec-Fetch-Site", "cross-site")
	csrfRes, err := http.DefaultClient.Do(csrfReq)
	if err != nil {
		t.Fatal(err)
	}
	csrfRes.Body.Close()
	if csrfRes.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 blocking cross-site Sec-Fetch-Site request, got %d", csrfRes.StatusCode)
	}

	extReadReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/tree", nil)
	extReadReq.Header.Set("Origin", "chrome-extension://abcdefghijklmnopabcdefghijklmnop")
	extReadRes, err := http.DefaultClient.Do(extReadReq)
	if err != nil {
		t.Fatal(err)
	}
	extReadRes.Body.Close()
	if extReadRes.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 blocking browser extension from reading /api/v1/tree, got %d", extReadRes.StatusCode)
	}

	outsideSecret := filepath.Join(ws, "outside-secret.md")
	_ = os.WriteFile(outsideSecret, []byte("# Secret Outside Vault\n"), 0o600)
	symlinkNote := filepath.Join(vaultDir, "arch", "SymlinkEscape.md")
	if symlinkErr := os.Symlink(outsideSecret, symlinkNote); symlinkErr == nil {
		symPut, _ := json.Marshal(map[string]string{
			"rel_path": "arch/SymlinkEscape.md",
			"content":  "overwrite attempt",
		})
		symReq, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/note", bytes.NewReader(symPut))
		symReq.Header.Set("Content-Type", "application/json")
		symRes, err := http.DefaultClient.Do(symReq)
		if err != nil {
			t.Fatal(err)
		}
		symRes.Body.Close()
		if symRes.StatusCode == http.StatusOK {
			t.Fatalf("expected symlink escape outside vault to be rejected, got 200")
		}
	}
}
