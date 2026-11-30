package mcp_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r17v/axoloom/internal/indexer"
	"github.com/r17v/axoloom/internal/mcp"
	"github.com/r17v/axoloom/internal/packs"
	"github.com/r17v/axoloom/internal/store"
)

func TestEndToEndWeaveAndMCPServer(t *testing.T) {
	ws := t.TempDir()
	vaultDir := filepath.Join(ws, "docs")
	repoDir := filepath.Join(ws, "billing-service")
	if err := os.MkdirAll(filepath.Join(vaultDir, "payments"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repoDir, "migrations"), 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. Write sample Markdown note with frontmatter, [!important] guardrail, [[WikiLink]], and code symbol span
	noteMD := `---
title: Billing Checkout Architecture
project: billing-service
tags:
  - payments
  - ledger
---

# Billing Checkout Architecture

Handles idempotent order charges and writes to ledger tables. See [[Refund Policy]].

> [!important] Permanent Billing Guardrails
> 1. Always store monetary amounts as integer cents (int64), never floats.
> 2. Lock order rows before capture inside ` + "`CaptureOrderCharge`" + `.

## Core Flow
The HTTP handler delegates capture logic to ` + "`CaptureOrderCharge`" + ` which persists records into ` + "`ledger_entries`" + `.
`
	if err := os.WriteFile(filepath.Join(vaultDir, "payments", "Checkout.md"), []byte(noteMD), 0o644); err != nil {
		t.Fatal(err)
	}
	refundMD := "# Refund Policy\n\nLinks back to [[Billing Checkout Architecture]].\n"
	if err := os.WriteFile(filepath.Join(vaultDir, "payments", "Refund Policy.md"), []byte(refundMD), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Write sample Go source, unit test caller, and SQL table migration
	goSrc := `package billing

// CaptureOrderCharge executes an idempotent integer-cent capture.
func CaptureOrderCharge(orderID string, cents int64) error {
	return nil
}

func HandleCheckoutHTTP(id string) error {
	return CaptureOrderCharge(id, 4900)
}
`
	goTestSrc := `package billing

import "testing"

func TestCaptureOrderCharge(t *testing.T) {
	if err := CaptureOrderCharge("ord_1", 1000); err != nil {
		t.Fatal(err)
	}
}
`
	sqlSrc := `CREATE TABLE IF NOT EXISTS ledger_entries (
	id TEXT PRIMARY KEY,
	amount_cents BIGINT NOT NULL
);
`
	if err := os.WriteFile(filepath.Join(repoDir, "checkout.go"), []byte(goSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "checkout_test.go"), []byte(goTestSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "migrations", "001_ledger.sql"), []byte(sqlSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. Initialize packs & index both vault and code repo
	if _, err := packs.InitWorkspace(ws, vaultDir, []string{repoDir}); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	st, err := store.Open(filepath.Join(ws, ".axoloom", "index.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	if _, err := indexer.IndexVault(st, vaultDir); err != nil {
		t.Fatalf("IndexVault: %v", err)
	}
	if _, err := indexer.IndexCodeRepo(st, repoDir); err != nil {
		t.Fatalf("IndexCodeRepo: %v", err)
	}
	if err := st.ResolveEdges(); err != nil {
		t.Fatalf("ResolveEdges: %v", err)
	}

	// 4. Exercise MCP JSON-RPC stdio server across initialize, tools/list, remember, session_boot, context, blast, and handoff
	requests := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"axoloom_context","arguments":{"query":"idempotent refund policy","project":"billing-service","budget_tokens":1200}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"axoloom_blast_radius","arguments":{"target":"CaptureOrderCharge"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"axoloom_handoff_write","arguments":{"device":"mobile-termux","summary":"Verified checkout ledger capture flow."}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"axoloom_remember","arguments":{"title":"Integer Cents Only","body":"Never use float64 for money.","scope":"billing-service","category":"architecture"}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"axoloom_session_boot","arguments":{"project":"billing-service"}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"axoloom_read_symbol","arguments":{"symbol":"CaptureOrderCharge"}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"axoloom_read_note","arguments":{"note":"Billing Checkout Architecture"}}}`,
		`{"jsonrpc":"2.0","id":10,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":11,"method":"resources/read","params":{"uri":"axoloom://guardrails"}}`,
		`{"jsonrpc":"2.0","id":12,"method":"prompts/list"}`,
		`{"jsonrpc":"2.0","id":13,"method":"prompts/get","params":{"name":"axoloom-boot","arguments":{"project":"billing-service","task":"refund capture"}}}`,
		`{"jsonrpc":"2.0","id":14,"method":"tools/call","params":{"name":"axoloom_architecture_map","arguments":{"project":"billing-service"}}}`,
		`{"jsonrpc":"2.0","id":15,"method":"tools/call","params":{"name":"axoloom_blast_radius","arguments":{"target":"OrderCharge"}}}`,
	}

	var outBuf bytes.Buffer
	srv := &mcp.Server{Store: st, WorkDir: ws, Vault: vaultDir, Repos: []string{repoDir}, TokenBudget: 1200}
	if err := srv.ServeStdio(strings.NewReader(strings.Join(requests, "\n")+"\n"), &outBuf); err != nil {
		t.Fatalf("ServeStdio: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(outBuf.String()), "\n")
	if len(lines) != 15 {
		t.Fatalf("expected 15 JSON-RPC responses (notification skipped), got %d:\n%s", len(lines), outBuf.String())
	}

	// Verify context packet (response #3, index 2) contains guardrail, note, AND woven AST symbol CaptureOrderCharge
	var ctxResp struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[2]), &ctxResp); err != nil {
		t.Fatal(err)
	}
	if ctxResp.Result.IsError || len(ctxResp.Result.Content) == 0 {
		t.Fatalf("unexpected error in axoloom_context: %+v", ctxResp)
	}
	ctxText := ctxResp.Result.Content[0].Text
	for _, want := range []string{"Permanent Billing Guardrails", "Billing Checkout Architecture", "CaptureOrderCharge", "ledger_entries"} {
		if !strings.Contains(ctxText, want) {
			t.Errorf("context packet missing expected woven item %q:\n%s", want, ctxText)
		}
	}

	// Verify blast radius (response #4, index 3) traces HandleCheckoutHTTP caller, checkout_test.go, and Checkout.md note
	if err := json.Unmarshal([]byte(lines[3]), &ctxResp); err != nil {
		t.Fatal(err)
	}
	blastText := ctxResp.Result.Content[0].Text
	for _, want := range []string{"HandleCheckoutHTTP", "checkout_test.go", "Billing Checkout Architecture"} {
		if !strings.Contains(blastText, want) {
			t.Errorf("blast radius missing %q:\n%s", want, blastText)
		}
	}

	// Verify axoloom_read_symbol (response #8, index 7) returns exact function body & callers
	if err := json.Unmarshal([]byte(lines[7]), &ctxResp); err != nil {
		t.Fatal(err)
	}
	if ctxResp.Result.IsError || !strings.Contains(ctxResp.Result.Content[0].Text, "func CaptureOrderCharge(orderID string, cents int64)") {
		t.Fatalf("expected axoloom_read_symbol to return exact function body, got: %s", ctxResp.Result.Content[0].Text)
	}

	// Verify axoloom_read_note (response #9, index 8) returns full Markdown note
	if err := json.Unmarshal([]byte(lines[8]), &ctxResp); err != nil {
		t.Fatal(err)
	}
	if ctxResp.Result.IsError || !strings.Contains(ctxResp.Result.Content[0].Text, "Handles idempotent order charges") {
		t.Fatalf("expected axoloom_read_note to return full Markdown content, got: %s", ctxResp.Result.Content[0].Text)
	}

	// Verify axoloom_architecture_map (response #14, index 13) includes onboarding tech_stack & sql_tables
	if err := json.Unmarshal([]byte(lines[13]), &ctxResp); err != nil {
		t.Fatal(err)
	}
	archText := ctxResp.Result.Content[0].Text
	for _, want := range []string{`"onboarding"`, `"tech_stack"`, `".go"`, `"ledger_entries"`} {
		if !strings.Contains(archText, want) {
			t.Fatalf("expected axoloom_architecture_map to include %s, got: %s", want, archText)
		}
	}

	// Verify fuzzy axoloom_blast_radius (response #15, index 14) resolves CaptureOrderCharge from partial "OrderCharge"
	if err := json.Unmarshal([]byte(lines[14]), &ctxResp); err != nil {
		t.Fatal(err)
	}
	if ctxResp.Result.IsError || !strings.Contains(ctxResp.Result.Content[0].Text, "CaptureOrderCharge") {
		t.Fatalf("expected fuzzy axoloom_blast_radius to match CaptureOrderCharge, got: %s", ctxResp.Result.Content[0].Text)
	}

	// Verify axoloom_explore one-shot verbatim source + cross-call SHA dedup + invalidation on file edit
	longGo := `package billing

// CaptureOrderCharge executes an idempotent integer-cent capture with ledger audit.
func CaptureOrderCharge(orderID string, cents int64) error {
	if orderID == "" {
		return nil
	}
	if cents <= 0 {
		return nil
	}
	_ = orderID
	_ = cents
	return nil
}

func HandleCheckoutHTTP(id string) error {
	return CaptureOrderCharge(id, 4900)
}
`
	if err := os.WriteFile(filepath.Join(repoDir, "checkout.go"), []byte(longGo), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _ = indexer.IndexCodeRepo(st, repoDir)
	_ = st.ResolveEdges()

	exp1, isErr := srv.ExecuteTool("axoloom_explore", map[string]any{"query": "CaptureOrderCharge", "project": "billing-service"})
	if isErr || !strings.Contains(exp1, "func CaptureOrderCharge") || !strings.Contains(exp1, "Permanent Billing Guardrails") {
		t.Fatalf("expected axoloom_explore 1st call to return verbatim code + guardrails, got err=%v: %s", isErr, exp1)
	}
	exp2, isErr := srv.ExecuteTool("axoloom_explore", map[string]any{"query": "CaptureOrderCharge", "project": "billing-service"})
	if isErr || !strings.Contains(exp2, `"deduped":true`) || !strings.Contains(exp2, "already delivered in this session") {
		t.Fatalf("expected axoloom_explore 2nd call to dedup unchanged span, got err=%v: %s", isErr, exp2)
	}
	// Modify file -> SHA changes -> 3rd call MUST re-emit updated source instead of stale pointer
	editedGo := strings.Replace(longGo, "return nil\n}", "return nil // updated-sentinel\n}", 1)
	if err := os.WriteFile(filepath.Join(repoDir, "checkout.go"), []byte(editedGo), 0o644); err != nil {
		t.Fatal(err)
	}
	exp3, isErr := srv.ExecuteTool("axoloom_explore", map[string]any{"query": "CaptureOrderCharge", "project": "billing-service"})
	if isErr || !strings.Contains(exp3, "updated-sentinel") || strings.Contains(exp3, `"deduped":true`) {
		t.Fatalf("expected axoloom_explore 3rd call after file edit to invalidate dedup and re-emit updated source, got err=%v: %s", isErr, exp3)
	}
}

func TestV071ProjectIsolationRankingCompactMapAndDriftFilter(t *testing.T) {
	tmp := t.TempDir()
	vaultDir := filepath.Join(tmp, "vault")
	alphaDir := filepath.Join(tmp, "alpha-svc")
	betaDir := filepath.Join(tmp, "beta-svc")
	for _, d := range []string{vaultDir, alphaDir, betaDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Note referencing a .css asset under app/ (must NOT trigger broken_synapses false positive)
	note := "---\ntitle: Alpha Spec\nproject: alpha-svc\n---\n# Alpha Spec\nUI styles live in `app/theme/card.module.css` and `app/globals.css`.\nCalls `verifyAlphaPin`.\n"
	_ = os.WriteFile(filepath.Join(vaultDir, "Alpha Spec.md"), []byte(note), 0o644)

	alphaTS := `export function hashSecret(raw: string): string {
  return "alpha:" + raw;
}

export async function verifyAlphaPin(
  pin: string,
): Promise<{ ok: boolean }> {
  const digest = hashSecret(pin);
  if (!digest) {
    return { ok: false };
  }
  return { ok: true };
}
`
	alphaTest := `import { hashSecret, verifyAlphaPin } from "./auth.ts";
export function testAlpha() {
  return verifyAlphaPin(hashSecret("1234"));
}
`
	betaTS := `export function hashSecret(raw: string): string {
  return "beta:" + raw;
}
`
	betaTest := `import { hashSecret } from "./auth.ts";
export function testBeta() {
  return hashSecret("9999");
}
`
	_ = os.WriteFile(filepath.Join(alphaDir, "auth.ts"), []byte(alphaTS), 0o644)
	_ = os.WriteFile(filepath.Join(alphaDir, "alpha.test.ts"), []byte(alphaTest), 0o644)
	_ = os.WriteFile(filepath.Join(betaDir, "auth.ts"), []byte(betaTS), 0o644)
	_ = os.WriteFile(filepath.Join(betaDir, "beta.test.ts"), []byte(betaTest), 0o644)

	st, err := store.Open(filepath.Join(tmp, "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_, _ = indexer.IndexVault(st, vaultDir)
	_, _ = indexer.IndexCodeRepo(st, alphaDir)
	_, _ = indexer.IndexCodeRepo(st, betaDir)
	_ = st.ResolveEdges()
	indexer.SynthesizeAllBlueprints(st, []string{alphaDir, betaDir})

	srv := &mcp.Server{
		Store:   st,
		WorkDir: tmp,
		Vault:   vaultDir,
		Repos:   []string{alphaDir, betaDir},
	}

	// 1. Blast radius scoped to alpha-svc must NEVER leak beta-svc
	brAlpha, isErr := srv.ExecuteTool("axoloom_blast_radius", map[string]any{"target": "hashSecret", "project": "alpha-svc"})
	if isErr || !strings.Contains(brAlpha, "alpha-svc") || strings.Contains(brAlpha, "beta-svc") || strings.Contains(brAlpha, "beta.test.ts") {
		t.Fatalf("expected project-isolated blast radius for alpha-svc, got err=%v: %s", isErr, brAlpha)
	}

	// 2. read_symbol on TypeScript function must return full body (including digest check), not just header
	rs, isErr := srv.ExecuteTool("axoloom_read_symbol", map[string]any{"symbol": "verifyAlphaPin", "project": "alpha-svc"})
	if isErr || !strings.Contains(rs, "const digest = hashSecret(pin)") || !strings.Contains(rs, "return { ok: true }") {
		t.Fatalf("expected full TypeScript function body in read_symbol, got err=%v: %s", isErr, rs)
	}

	// 3. explore with multi-word natural query containing exact symbol must return verifyAlphaPin body & 0 beta leaks
	exp, isErr := srv.ExecuteTool("axoloom_explore", map[string]any{
		"query":         "verifyAlphaPin authorization pin check logic",
		"project":       "alpha-svc",
		"budget_tokens": 1500,
	})
	if isErr || !strings.Contains(exp, "const digest = hashSecret(pin)") || strings.Contains(exp, "beta-svc") {
		t.Fatalf("expected explore to rank exact TS symbol first without cross-project leaks, got err=%v: %s", isErr, exp)
	}

	// 4. architecture_map defaults to compact mode
	am, isErr := srv.ExecuteTool("axoloom_architecture_map", map[string]any{"project": "alpha-svc"})
	if isErr || !strings.Contains(am, `"detail":"compact"`) || !strings.Contains(am, `"node_count"`) {
		t.Fatalf("expected compact architecture_map by default, got err=%v: %s", isErr, am)
	}

	// 5. Drift report must NOT flag .css assets as broken_synapses
	drift, err := st.ComputeDriftReport([]string{alphaDir}, "alpha-svc")
	if err != nil {
		t.Fatal(err)
	}
	for _, bs := range drift.BrokenSynapses {
		if strings.HasSuffix(bs.Missing, ".css") {
			t.Fatalf("unexpected .css false positive in broken_synapses: %+v", bs)
		}
	}
}

func TestV072ExploreHardTokenBudgetAndPrefixCollision(t *testing.T) {
	tmp := t.TempDir()
	vaultDir := filepath.Join(tmp, "vault")
	coreDir := filepath.Join(tmp, "crm-core")
	mobileDir := filepath.Join(tmp, "crm-core-mobile")
	for _, d := range []string{vaultDir, coreDir, mobileDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	longBody := strings.Repeat("  const step = validatePayload(input);\n", 120)
	coreTS := "export function syncContactRecord(input: string) {\n" + longBody + "  return input;\n}\n"
	mobileTS := "export function syncContactRecord(input: string) {\n  return 'mobile-only-marker:' + input;\n}\n"
	_ = os.WriteFile(filepath.Join(coreDir, "sync.ts"), []byte(coreTS), 0o644)
	_ = os.WriteFile(filepath.Join(mobileDir, "sync.ts"), []byte(mobileTS), 0o644)
	_ = os.WriteFile(filepath.Join(vaultDir, "Mobile.md"), []byte("---\ntitle: Mobile Only\nproject: crm-core-mobile\n---\n> [!important] Mobile Secret Guard\n> mobile-only-guardrail-token\n"), 0o644)

	st, err := store.Open(filepath.Join(tmp, "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_, _ = indexer.IndexVault(st, vaultDir)
	_, _ = indexer.IndexCodeRepo(st, coreDir)
	_, _ = indexer.IndexCodeRepo(st, mobileDir)
	_ = st.ResolveEdges()

	srv := &mcp.Server{
		Store:   st,
		WorkDir: tmp,
		Vault:   vaultDir,
		Repos:   []string{coreDir, mobileDir},
	}

	// 1. Prefix collision: crm-core MUST NOT leak crm-core-mobile
	exp, isErr := srv.ExecuteTool("axoloom_explore", map[string]any{
		"query":         "syncContactRecord",
		"project":       "crm-core",
		"budget_tokens": 1200,
	})
	if isErr {
		t.Fatalf("unexpected error: %s", exp)
	}
	if strings.Contains(exp, "crm-core-mobile") || strings.Contains(exp, "mobile-only-marker") || strings.Contains(exp, "mobile-only-guardrail-token") {
		t.Fatalf("prefix collision leak in axoloom_explore: %s", exp)
	}
	if tok := store.EstimateTokens(exp); tok > 1200 {
		t.Fatalf("explore exceeded budget_tokens=1200: got %d tokens", tok)
	}

	// 2. Small hard budget cap (300 tokens) must still hold on oversized function body
	expSmall, isErr := srv.ExecuteTool("axoloom_explore", map[string]any{
		"query":         "syncContactRecord",
		"project":       "crm-core",
		"budget_tokens": 300,
		"force":         true,
	})
	if isErr {
		t.Fatalf("unexpected error: %s", expSmall)
	}
	if tok := store.EstimateTokens(expSmall); tok > 300 {
		t.Fatalf("explore exceeded small budget_tokens=300: got %d tokens (%d bytes)", tok, len(expSmall))
	}
}
