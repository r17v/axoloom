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
