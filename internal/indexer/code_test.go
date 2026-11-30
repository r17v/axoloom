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
