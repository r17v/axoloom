package indexer_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/r17v/axoloom/internal/indexer"
	"github.com/r17v/axoloom/internal/store"
)

func TestDeepCodeAndORMIndexing(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "billing-app")
	if err := os.MkdirAll(filepath.Join(repo, "prisma"), 0o755); err != nil {
		t.Fatal(err)
	}

	tsSrc := `
import { Injectable, Controller, Post } from '@nestjs/common';
import { pgTable } from 'drizzle-orm/pg-core';

export const ledgerEntries = pgTable("ledger_entries", {});

export const CheckoutSummary = ({ total }: { total: number }) => {
  return total;
};

@Controller('api/v1/invoices')
export class InvoiceController {
  @Post('settle')
  async settleInvoice(id: string) {
    return id;
  }
}
`
	pySrc := `
class PaymentWorker:
    @router.post("/api/v1/webhooks/stripe")
    async def process_webhook(self, payload: dict):
        return True
`
	dartSrc := `
class InvoiceCard extends StatelessWidget {
  @override
  Widget build(BuildContext context) {
    return Container();
  }
}
`
	prismaSrc := `
model Subscription {
  id String @id
  @@map("subscriptions")
}
`
	_ = os.WriteFile(filepath.Join(repo, "invoice.controller.ts"), []byte(tsSrc), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "worker.py"), []byte(pySrc), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "invoice_card.dart"), []byte(dartSrc), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "prisma", "schema.prisma"), []byte(prismaSrc), 0o644)

	st, err := store.Open(filepath.Join(tmp, "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	count, err := indexer.IndexCodeRepo(st, repo)
	if err != nil || count != 4 {
		t.Fatalf("expected 4 files indexed, got count=%d err=%v", count, err)
	}
	_ = st.ResolveEdges()

	nodes, _, err := st.ProjectNodesAndEdges("billing-app")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, n := range nodes {
		found[n.Kind+":"+n.Name] = true
	}

	for _, want := range []string{
		"function:CheckoutSummary",
		"type:InvoiceController",
		"function:settleInvoice",
		"endpoint:/api/v1/invoices/settle",
		"table:ledger_entries",
		"type:PaymentWorker",
		"function:process_webhook",
		"endpoint:/api/v1/webhooks/stripe",
		"type:InvoiceCard",
		"function:build",
		"table:Subscription",
		"table:subscriptions",
	} {
		if !found[want] {
			t.Fatalf("missing expected AST/ORM node %q in indexed set: %v", want, found)
		}
	}
}

func TestAstroSwiftPhpRustAndVaultAliasIndexing(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "acme-web")
	if err := os.MkdirAll(filepath.Join(repo, "src", "pages", "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "src", "components"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "ios"), 0o755); err != nil {
		t.Fatal(err)
	}

	astroPage := `---
import BookingCard from '../components/BookingCard.astro';
export function formatPlanPrice(cents: number) {
  return cents / 100;
}
---
<main>
  <BookingCard />
</main>
`
	astroComp := `---
export interface BookingProps { store: string; }
---
<section>Book</section>
`
	apiRoute := `export async function POST(req: Request) { return new Response("ok"); }`
	swiftSrc := `class SessionManager {
  func refreshToken() -> Bool { return true }
}`
	phpSrc := `<?php
class PromoShortcode {
  public function render_banner() { return "ok"; }
}`
	rustSrc := `pub struct RateLimiter;
pub fn check_quota(id: &str) -> bool { true }`

	_ = os.WriteFile(filepath.Join(repo, "src", "pages", "pricing.astro"), []byte(astroPage), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "src", "components", "BookingCard.astro"), []byte(astroComp), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "src", "pages", "api", "track.ts"), []byte(apiRoute), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "ios", "Session.swift"), []byte(swiftSrc), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "shortcode.php"), []byte(phpSrc), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "limiter.rs"), []byte(rustSrc), 0o644)

	vault := filepath.Join(tmp, "vault")
	_ = os.MkdirAll(filepath.Join(vault, "3. Clients", "Acme Storefront"), 0o755)
	_ = os.MkdirAll(filepath.Join(vault, "2. Internal", "billing-crm", "1. Auth & Webhooks"), 0o755)
	_ = os.WriteFile(filepath.Join(vault, "3. Clients", "Acme Storefront", "SEO Spec.md"), []byte("# Storefront Spec\n\nUses `BookingCard` and `/api/track`.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(vault, "2. Internal", "billing-crm", "1. Auth & Webhooks", "Webhook.md"), []byte("# Webhook\n\nAuth spec.\n"), 0o644)

	st, err := store.Open(filepath.Join(tmp, "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	cnt, err := indexer.IndexCodeRepo(st, repo)
	if err != nil || cnt != 6 {
		t.Fatalf("expected 6 multi-language files indexed, got cnt=%d err=%v", cnt, err)
	}
	vcnt, err := indexer.IndexVaultWithOptions(st, vault, indexer.VaultIndexOptions{
		Repos:          []string{repo, filepath.Join(tmp, "billing-crm")},
		ProjectAliases: map[string]string{"Acme Storefront": "acme-web"},
	})
	if err != nil || vcnt != 2 {
		t.Fatalf("expected 2 vault notes indexed, got cnt=%d err=%v", vcnt, err)
	}
	if err := st.ResolveEdges(); err != nil {
		t.Fatal(err)
	}

	nodes, _, err := st.ProjectNodesAndEdges("acme-web")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, n := range nodes {
		found[n.Kind+":"+n.Name] = true
	}
	for _, want := range []string{
		"function:formatPlanPrice",
		"type:BookingCard",
		"endpoint:/pricing",
		"endpoint:/api/track",
		"type:SessionManager",
		"function:refreshToken",
		"type:PromoShortcode",
		"function:render_banner",
		"type:RateLimiter",
		"function:check_quota",
		"note:SEO Spec",
	} {
		if !found[want] {
			t.Fatalf("missing expected unified acme-web node %q; got %v", want, found)
		}
	}

	// Verify nested numbered subfolder inside billing-crm inherits billing-crm project
	crmNodes, _, err := st.ProjectNodesAndEdges("billing-crm")
	if err != nil || len(crmNodes) != 1 || crmNodes[0].Project != "billing-crm" {
		t.Fatalf("expected nested numbered subfolder note mapped to billing-crm, got %+v (err=%v)", crmNodes, err)
	}

	// Verify fuzzy BlastRadius fallback & onboarding digest
	br, err := st.BlastRadius("PlanPrice")
	if err != nil || len(br.MatchedNodes) == 0 {
		t.Fatalf("expected fuzzy BlastRadius to match formatPlanPrice, got %+v (err=%v)", br, err)
	}
	onboard, err := st.BuildProjectOnboarding("acme-web")
	if err != nil || onboard.TechStack[".astro"] != 2 || len(onboard.Domains) == 0 || len(onboard.KeySpecs) == 0 {
		t.Fatalf("unexpected onboarding digest: %+v (err=%v)", onboard, err)
	}
}

func TestImportAliasResolverCyclesAffectedAndExtraLanguages(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "poly-repo")
	if err := os.MkdirAll(filepath.Join(repo, "src"), 0o755); err != nil {
		t.Fatal(err)
	}

	tsconfig := `{
  // JSONC comment should be handled cleanly
  "compilerOptions": {
    "baseUrl": ".",
    "paths": {
      "@/*": ["src/*"]
    }
  }
}`
	srcA := "import { calcTax } from '@/b';\nexport function runA() { return calcTax(100); }\n"
	srcB := "import { runA } from './a';\nimport { roundCents } from './utils';\nexport function calcTax(v: number) { return roundCents(v); }\n"
	srcUtils := "export function roundCents(v: number) { return Math.round(v); }\n"
	srcTest := "import { runA } from './a';\ntest('runA', () => runA());\n"
	csSrc := "[HttpGet(\"/api/v1/orders\")]\npublic class OrderController {\n  public string ListOrders() { return \"ok\"; }\n}\n"
	cppSrc := "#include \"math_core.h\"\nclass MatrixEngine {};\nint computeSum(int a, int b) { return a + b; }\n"
	hSrc := "int computeSum(int a, int b);\n"
	tfSrc := "resource \"aws_s3_bucket\" \"archive\" {}\nmodule \"vpc_network\" {}\n"

	_ = os.WriteFile(filepath.Join(repo, "tsconfig.json"), []byte(tsconfig), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "src", "a.ts"), []byte(srcA), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "src", "b.ts"), []byte(srcB), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "src", "utils.ts"), []byte(srcUtils), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "src", "app.test.ts"), []byte(srcTest), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "OrderController.cs"), []byte(csSrc), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "engine.cpp"), []byte(cppSrc), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "math_core.h"), []byte(hSrc), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "main.tf"), []byte(tfSrc), 0o644)

	st, err := store.Open(filepath.Join(tmp, "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	cnt, err := indexer.IndexCodeRepo(st, repo)
	if err != nil || cnt != 8 {
		t.Fatalf("expected 8 code files indexed, got cnt=%d err=%v", cnt, err)
	}
	if err := st.ResolveEdges(); err != nil {
		t.Fatal(err)
	}

	// Verify C#, C/C++, Terraform extraction
	nodes, edges, err := st.ProjectNodesAndEdges("poly-repo")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, n := range nodes {
		found[n.Kind+":"+n.Name] = true
	}
	for _, want := range []string{
		"endpoint:/api/v1/orders",
		"type:OrderController",
		"function:ListOrders",
		"type:MatrixEngine",
		"function:computeSum",
		"type:aws_s3_bucket.archive",
		"function:vpc_network",
	} {
		if !found[want] {
			t.Fatalf("missing expected symbol %q in %v", want, found)
		}
	}

	// Verify resolved local imports include tsconfig @/b -> file:poly-repo:src/b.ts and #include "math_core.h"
	resolvedImports := map[string]bool{}
	for _, e := range edges {
		if e.Rel == "imports" && e.DstID != "" {
			resolvedImports[e.SrcID+"->"+e.DstID] = true
		}
	}
	for _, wantEdge := range []string{
		"file:poly-repo:src/a.ts->file:poly-repo:src/b.ts",
		"file:poly-repo:src/b.ts->file:poly-repo:src/a.ts",
		"file:poly-repo:src/b.ts->file:poly-repo:src/utils.ts",
		"file:poly-repo:engine.cpp->file:poly-repo:math_core.h",
	} {
		if !resolvedImports[wantEdge] {
			t.Fatalf("missing expected resolved import edge %q; got %v", wantEdge, resolvedImports)
		}
	}

	// Verify circular import detection
	cycles, err := st.FindImportCycles("poly-repo")
	if err != nil || len(cycles) == 0 {
		t.Fatalf("expected circular import src/a.ts <-> src/b.ts, got %+v (err=%v)", cycles, err)
	}

	// Verify transitive affected test discovery: utils.ts <- b.ts <- a.ts <- app.test.ts
	aff, err := st.FindAffectedTests("poly-repo", []string{"src/utils.ts"})
	if err != nil || len(aff.Tests) == 0 {
		t.Fatalf("expected transitive affected test src/app.test.ts, got %+v (err=%v)", aff, err)
	}
	matchedTest := false
	for _, at := range aff.Tests {
		if filepath.Base(at.Path) == "app.test.ts" {
			matchedTest = true
		}
	}
	if !matchedTest {
		t.Fatalf("expected app.test.ts in affected tests, got %+v", aff.Tests)
	}
}

func TestV071BlockEndLinesAndBlueprintFlows(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "ledger-app")
	if err := os.MkdirAll(filepath.Join(repo, "server"), 0o755); err != nil {
		t.Fatal(err)
	}

	// TypeScript function with multi-line Promise<{ ... }> return type and nested sql`...` template literals
	tsSrc := `import { sql } from "./db.ts";

export async function verifyLedgerToken(
  tenantId: string | null,
  token: string,
): Promise<{ ok: boolean; reason?: string }> {
  const clean = token.trim();
  if (!clean) {
    return { ok: false, reason: "empty" };
  }
  const rows = await sql` + "`" + `
    SELECT id FROM ledger_tokens
    WHERE status = 'active'
      ${tenantId ? sql` + "`" + `AND tenant_id = ${tenantId}` + "`" + ` : sql` + "`" + `` + "`" + `}
  ` + "`" + `;
  if (rows.length === 0) {
    return { ok: false, reason: "missing" };
  }
  return { ok: true };
}

export async function handleLedgerRoute(req: any) {
  return verifyLedgerToken(req.tenantId, req.token);
}
`
	pySrc := `def compute_tax_cents(subtotal: int, rate_bps: int) -> int:
    if subtotal <= 0:
        return 0
    tax = (subtotal * rate_bps) // 10000
    return tax

def next_fn():
    return 1
`
	sqlSrc := `CREATE TABLE ledger_tokens (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL,
  status text NOT NULL
);
`
	_ = os.WriteFile(filepath.Join(repo, "server", "auth.ts"), []byte(tsSrc), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "server", "tax.py"), []byte(pySrc), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "server", "schema.sql"), []byte(sqlSrc), 0o644)

	st, err := store.Open(filepath.Join(tmp, "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if _, err := indexer.IndexCodeRepo(st, repo); err != nil {
		t.Fatal(err)
	}
	if err := st.ResolveEdges(); err != nil {
		t.Fatal(err)
	}
	if err := indexer.SynthesizeProjectBlueprint(st, "ledger-app", repo); err != nil {
		t.Fatal(err)
	}

	nodes, _, err := st.ProjectNodesAndEdges("ledger-app")
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]store.Node{}
	for _, n := range nodes {
		if n.Kind == "function" {
			byName[n.Name] = n
		}
	}

	tsFn := byName["verifyLedgerToken"]
	if tsFn.LineStart != 3 || tsFn.LineEnd < 18 {
		t.Fatalf("expected verifyLedgerToken lines 3..19, got %d..%d", tsFn.LineStart, tsFn.LineEnd)
	}
	pyFn := byName["compute_tax_cents"]
	if pyFn.LineStart != 1 || pyFn.LineEnd != 5 {
		t.Fatalf("expected compute_tax_cents lines 1..5, got %d..%d", pyFn.LineStart, pyFn.LineEnd)
	}

	_, tours, err := st.ListBlueprint("ledger-app")
	if err != nil {
		t.Fatal(err)
	}
	hasFlow := false
	for _, tour := range tours {
		if len(tour.NodeIDs) >= 3 && tour.Title != "" && len(tour.Title) > 5 && tour.Title[:5] == "Flow:" {
			hasFlow = true
		}
	}
	if !hasFlow {
		t.Fatalf("expected synthesized Blueprint Flow tour with >=3 nodes, got %+v", tours)
	}
}

func TestAll22LanguagesCoverageAndMalformedSyntax(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "matrix-repo")
	if err := os.MkdirAll(filepath.Join(repo, "src"), 0o755); err != nil {
		t.Fatal(err)
	}

	fixtures := map[string]string{
		"src/helper.js": `export function formatMoney(cents) {
  return (cents / 100).toFixed(2);
}
`,
		"src/module.mjs": `import { formatMoney } from "./helper.js";
export function buildSummary(total) {
  return formatMoney(total);
}
`,
		"src/Card.jsx": `import { formatMoney } from "./helper.js";
export function PriceCard({ amount }) {
  return <div>{formatMoney(amount)}</div>;
}
`,
		"src/InvoiceService.java": `public class InvoiceService {
  public int computeTotal(int qty, int price) {
    return qty * price;
  }
}
`,
		"src/PaymentRouter.kt": `class PaymentRouter {
  fun routeCharge(amount: Int): Boolean {
    return amount > 0
  }
}
`,
		"src/billing_job.rb": `class BillingJob
  def run_settlement(order_id)
    if order_id
      return true
    end
    false
  end
end
`,
		"src/Widget.vue": `<script setup lang="ts">
import { formatMoney } from "./helper.js";
export function loadWidget(val: number) {
  return formatMoney(val);
}
</script>
<template>
  <PriceCard />
</template>
`,
		"src/Banner.svelte": `<script lang="ts">
import { formatMoney } from "./helper.js";
export function renderBanner(val: number) {
  return formatMoney(val);
}
</script>
<PriceCard />
`,
		"src/checksum.c": `#include "checksum.h"
int compute_crc(const char *buf, int len) {
  int sum = 0;
  for (int i = 0; i < len; i++) {
    sum += buf[i];
  }
  return sum;
}
`,
		"src/checksum.h": `int compute_crc(const char *buf, int len);
`,
		// Malformed / unclosed braces and incomplete string must never panic or loop infinitely
		"src/broken.ts": `export function unclosedHandler(x: string) {
  const s = "unterminated string {
  if (x) {
    return x;
`,
	}

	for rel, content := range fixtures {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	st, err := store.Open(filepath.Join(tmp, "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	cnt, err := indexer.IndexCodeRepo(st, repo)
	if err != nil || cnt != len(fixtures) {
		t.Fatalf("expected %d fixture files indexed, got cnt=%d err=%v", len(fixtures), cnt, err)
	}
	if err := st.ResolveEdges(); err != nil {
		t.Fatal(err)
	}

	nodes, edges, err := st.ProjectNodesAndEdges("matrix-repo")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]store.Node{}
	for _, n := range nodes {
		found[n.Kind+":"+n.Name] = n
	}

	expected := []string{
		"function:formatMoney",
		"function:buildSummary",
		"function:PriceCard",
		"type:InvoiceService",
		"function:computeTotal",
		"type:PaymentRouter",
		"function:routeCharge",
		"type:BillingJob",
		"function:run_settlement",
		"function:loadWidget",
		"function:renderBanner",
		"function:compute_crc",
		"function:unclosedHandler",
	}
	for _, key := range expected {
		n, ok := found[key]
		if !ok {
			t.Fatalf("missing extracted symbol %q from 22-language matrix", key)
		}
		if n.LineStart < 1 || n.LineEnd < n.LineStart {
			t.Fatalf("invalid line span for %q: %d..%d", key, n.LineStart, n.LineEnd)
		}
	}

	// Verify Ruby multi-line def end detection (lines 2..7)
	rbFn := found["function:run_settlement"]
	if rbFn.LineStart != 2 || rbFn.LineEnd != 7 {
		t.Fatalf("expected Ruby run_settlement lines 2..7, got %d..%d", rbFn.LineStart, rbFn.LineEnd)
	}
	// Verify C multi-line function end detection in checksum.c (lines 2..8, distinct from checksum.h prototype on line 1)
	var cFn store.Node
	for _, n := range nodes {
		if n.Kind == "function" && n.Name == "compute_crc" && filepath.Base(n.Path) == "checksum.c" {
			cFn = n
		}
	}
	if cFn.LineStart != 2 || cFn.LineEnd != 8 {
		t.Fatalf("expected C compute_crc in checksum.c lines 2..8, got %d..%d", cFn.LineStart, cFn.LineEnd)
	}

	// Verify resolved imports across .mjs, .jsx, .vue, .svelte, and .c -> .h
	resolved := map[string]bool{}
	for _, e := range edges {
		if e.Rel == "imports" && e.DstID != "" {
			resolved[e.SrcID+"->"+e.DstID] = true
		}
	}
	for _, want := range []string{
		"file:matrix-repo:src/module.mjs->file:matrix-repo:src/helper.js",
		"file:matrix-repo:src/Card.jsx->file:matrix-repo:src/helper.js",
		"file:matrix-repo:src/Widget.vue->file:matrix-repo:src/helper.js",
		"file:matrix-repo:src/Banner.svelte->file:matrix-repo:src/helper.js",
		"file:matrix-repo:src/checksum.c->file:matrix-repo:src/checksum.h",
	} {
		if !resolved[want] {
			t.Fatalf("missing resolved import edge %q; got %v", want, resolved)
		}
	}
}
