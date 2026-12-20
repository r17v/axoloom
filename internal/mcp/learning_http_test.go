package mcp_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/r17v/axoloom/internal/mcp"
	"github.com/r17v/axoloom/internal/store"
)

func TestLearningMemoryLoopAndFrozenSnapshot(t *testing.T) {
	ws := t.TempDir()
	st, err := store.Open(filepath.Join(ws, ".axoloom", "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := &mcp.Server{
		Store:     st,
		WorkDir:   ws,
		Vault:     ws,
		MemoryDir: filepath.Join(ws, "memory"),
	}

	// 1. Initial boot captures frozen snapshot
	boot1Text, isErr := srv.ExecuteTool("axoloom_session_boot", map[string]any{"project": "acme"})
	if isErr {
		t.Fatalf("boot1 error: %s", boot1Text)
	}
	var boot1 map[string]any
	if err := json.Unmarshal([]byte(boot1Text), &boot1); err != nil {
		t.Fatal(err)
	}
	if boot1["snapshot_cached"] != false {
		t.Fatalf("expected first boot snapshot_cached=false, got %v", boot1["snapshot_cached"])
	}

	// 2. Writing memory mid-session keeps frozen snapshot stable until refresh_snapshot=true
	remText, isErr := srv.ExecuteTool("axoloom_remember", map[string]any{
		"scope": "acme", "category": "workflow", "kind": "rule",
		"title": "Use Atomic Writes", "body": "Always write temp file then rename.",
	})
	if isErr {
		t.Fatalf("remember error: %s", remText)
	}

	boot2Text, _ := srv.ExecuteTool("axoloom_session_boot", map[string]any{"project": "acme"})
	var boot2 map[string]any
	_ = json.Unmarshal([]byte(boot2Text), &boot2)
	if boot2["snapshot_cached"] != true {
		t.Fatalf("expected second boot snapshot_cached=true, got %v", boot2["snapshot_cached"])
	}
	if bytes.Contains([]byte(boot2Text), []byte("Use Atomic Writes")) {
		// Wait: pending_candidates shouldn't have it, directives snapshot shouldn't have it yet.
		dirsBytes, _ := json.Marshal(boot2["directives"])
		if bytes.Contains(dirsBytes, []byte("Use Atomic Writes")) {
			t.Fatalf("frozen snapshot leaked mid-session directive before refresh_snapshot=true")
		}
	}

	boot3Text, _ := srv.ExecuteTool("axoloom_session_boot", map[string]any{"project": "acme", "refresh_snapshot": true})
	var boot3 map[string]any
	_ = json.Unmarshal([]byte(boot3Text), &boot3)
	dirs3, _ := json.Marshal(boot3["directives"])
	if !bytes.Contains(dirs3, []byte("Use Atomic Writes")) {
		t.Fatalf("expected refreshed boot snapshot to contain new directive, got %s", string(dirs3))
	}

	// 3. Repeated corrections (>=2) automatically create a candidate rule awaiting user approval
	r1Text, isErr := srv.ExecuteTool("axoloom_reflect", map[string]any{
		"project": "acme", "device": "dev-a",
		"task": "Fix checkout timeout", "user_correction": "never swallow context deadline errors in handlers",
	})
	if isErr {
		t.Fatalf("reflect1 error: %s", r1Text)
	}
	var r1 map[string]any
	_ = json.Unmarshal([]byte(r1Text), &r1)
	if r1["candidate_created"] != false {
		t.Fatalf("expected first correction not to create candidate, got %+v", r1)
	}

	r2Text, isErr := srv.ExecuteTool("axoloom_reflect", map[string]any{
		"project": "acme", "device": "dev-a",
		"task": "Fix webhook timeout", "user_correction": "never swallow context deadline errors on retry",
		"solution": "return HTTP 504 on deadline exceeded",
	})
	if isErr {
		t.Fatalf("reflect2 error: %s", r2Text)
	}
	var r2 map[string]any
	_ = json.Unmarshal([]byte(r2Text), &r2)
	if r2["candidate_created"] != true {
		t.Fatalf("expected second matching correction to create candidate, got %+v", r2)
	}
	candMap := r2["candidate"].(map[string]any)
	candID := int(candMap["id"].(float64))

	// 4. Approve candidate via axoloom_memory_manage
	listText, _ := srv.ExecuteTool("axoloom_memory_manage", map[string]any{"action": "list_candidates", "scope": "acme"})
	if !bytes.Contains([]byte(listText), []byte("Repeated correction")) {
		t.Fatalf("expected candidate in list_candidates, got %s", listText)
	}
	appText, isErr := srv.ExecuteTool("axoloom_memory_manage", map[string]any{"action": "approve", "id": float64(candID), "kind": "guardrail"})
	if isErr {
		t.Fatalf("approve error: %s", appText)
	}

	// 5. Recall episodes via FTS5
	epText, isErr := srv.ExecuteTool("axoloom_recall_episodes", map[string]any{"query": "context deadline", "project": "acme"})
	if isErr {
		t.Fatalf("recall_episodes error: %s", epText)
	}
	if !bytes.Contains([]byte(epText), []byte("Fix webhook timeout")) {
		t.Fatalf("expected episode search result, got %s", epText)
	}

	// 6. Reject/archive newly created directive via supersede + reject
	supText, isErr := srv.ExecuteTool("axoloom_memory_manage", map[string]any{
		"action": "supersede", "id": float64(candID), "scope": "acme", "body": "Propagate context deadline errors with HTTP 504.",
	})
	if isErr {
		t.Fatalf("supersede error: %s", supText)
	}
	var supResp map[string]any
	_ = json.Unmarshal([]byte(supText), &supResp)
	newID := supResp["directive"].(map[string]any)["id"].(float64)
	if rejText, rerr := srv.ExecuteTool("axoloom_memory_manage", map[string]any{"action": "reject", "id": newID}); rerr {
		t.Fatalf("reject error: %s", rejText)
	}
}

func TestStreamableHTTPMCP(t *testing.T) {
	ws := t.TempDir()
	st, err := store.Open(filepath.Join(ws, ".axoloom", "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := &mcp.Server{Store: st, WorkDir: ws, Vault: ws}

	// GET must return 405 Method Not Allowed
	getRec := httptest.NewRecorder()
	srv.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/mcp", nil))
	if getRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET /mcp, got %d", getRec.Code)
	}

	// initialize returns Mcp-Session-Id and version 0.8.0
	initReq := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	initRec := httptest.NewRecorder()
	srv.ServeHTTP(initRec, initReq)
	if initRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for initialize, got %d: %s", initRec.Code, initRec.Body.String())
	}
	sid := initRec.Header().Get("Mcp-Session-Id")
	if sid == "" {
		t.Fatalf("expected non-empty Mcp-Session-Id header")
	}
	if !bytes.Contains(initRec.Body.Bytes(), []byte(`"0.8.0"`)) {
		t.Fatalf("expected serverInfo version 0.8.0, got %s", initRec.Body.String())
	}

	// tools/list returns 18 tools
	listReq := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
	listReq.Header.Set("Mcp-Session-Id", sid)
	listRec := httptest.NewRecorder()
	srv.ServeHTTP(listRec, listReq)
	var listResp struct {
		Result struct {
			Tools []map[string]any `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Result.Tools) != 18 {
		t.Fatalf("expected 18 MCP tools, got %d", len(listResp.Result.Tools))
	}

	// Notification returns 202 Accepted
	notifReq := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	notifRec := httptest.NewRecorder()
	srv.ServeHTTP(notifRec, notifReq)
	if notifRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for notification, got %d", notifRec.Code)
	}

	// ping returns 200 OK
	pingReq := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","id":3,"method":"ping"}`))
	pingRec := httptest.NewRecorder()
	srv.ServeHTTP(pingRec, pingReq)
	if pingRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for ping, got %d", pingRec.Code)
	}
}
