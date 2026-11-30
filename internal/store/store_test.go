package store_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/r17v/axoloom/internal/store"
)

func TestProjectIsolationBlocksPrefixAndSuffixCollisions(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.Open(filepath.Join(tmp, "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Seed colliding project names: "alpha-svc", "alpha-svc-mobile", and "staging-alpha-svc"
	_, _ = st.SaveDirective("global", "rule", "Global Rule", "Applies everywhere", "user")
	_, _ = st.SaveDirective("alpha-svc", "rule", "Alpha Backend Rule", "Backend only", "user")
	_, _ = st.SaveDirective("alpha-svc-mobile", "rule", "Alpha Mobile Rule", "Mobile secret rule", "user")
	_, _ = st.SaveDirective("staging-alpha-svc", "rule", "Staging Rule", "Staging secret rule", "user")

	projects := []string{"alpha-svc", "alpha-svc-mobile", "staging-alpha-svc"}
	for _, p := range projects {
		codePath := filepath.Join(tmp, p, "orders.ts")
		testPath := filepath.Join(tmp, p, "orders.test.ts")
		notePath := filepath.Join(tmp, "vault", p+"-spec.md")

		if err := st.ReplaceFileIndex(codePath, "code:"+p, "h1:"+p,
			[]store.Node{
				{ID: "file:" + p + ":orders.ts", Kind: "file", Name: "orders.ts", Title: "orders.ts", Project: p, Path: codePath, LineStart: 1, LineEnd: 40, Summary: "Orders module for " + p},
				{ID: "function:" + p + ":orders.ts:processOrder:10", Kind: "function", Name: "processOrder", Title: "function processOrder", Project: p, Path: codePath, LineStart: 10, LineEnd: 35, Summary: "processOrder for " + p},
			},
			nil,
			nil,
		); err != nil {
			t.Fatal(err)
		}
		if err := st.ReplaceFileIndex(testPath, "code:"+p, "h2:"+p,
			[]store.Node{
				{ID: "file:" + p + ":orders.test.ts", Kind: "file", Name: "orders.test.ts", Title: "orders.test.ts", Project: p, Path: testPath, LineStart: 1, LineEnd: 20},
			},
			[]store.Edge{
				{SrcID: "file:" + p + ":orders.test.ts", DstName: "processOrder", DstID: "function:" + p + ":orders.ts:processOrder:10", Rel: "calls", Path: testPath, Line: 5, Weight: 0.9},
			},
			nil,
		); err != nil {
			t.Fatal(err)
		}
		if err := st.ReplaceFileIndex(notePath, "vault", "h3:"+p,
			[]store.Node{
				{ID: "note:" + p + "-spec.md", Kind: "note", Name: p + "-spec", Title: p + " Spec", Project: p, Path: notePath, LineStart: 1, LineEnd: 10, Summary: "Spec for processOrder in " + p, Body: "processOrder details for " + p, Status: "Active"},
			},
			nil,
			[]store.Guardrail{
				{Project: p, SourcePath: notePath, Title: p + " Guardrail", Body: "Never mix " + p},
			},
		); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveBlueprint(filepath.Join(tmp, p, ".bp"), p,
			[]store.LayerRecord{{ID: "layer:" + p + ":1", Project: p, Name: "L3: Core Logic", Description: "Core", NodeIDs: []string{"function:" + p + ":orders.ts:processOrder:10"}}},
			[]store.TourStep{{ID: "tour:" + p + ":1", Project: p, Order: 1, Title: "Flow " + p, Description: "Flow", NodeIDs: []string{"function:" + p + ":orders.ts:processOrder:10"}}},
		); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Directives: global + exact alpha-svc ONLY
	dirs, err := st.ListDirectives("alpha-svc")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		if d.Scope != "global" && !strings.EqualFold(d.Scope, "alpha-svc") {
			t.Fatalf("directive leak across prefix/suffix project: %+v", d)
		}
	}

	// 2. Guardrails: exact alpha-svc ONLY
	guards, err := st.ListGuardrails("alpha-svc", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(guards) != 1 || guards[0].Project != "alpha-svc" {
		t.Fatalf("expected exactly 1 alpha-svc guardrail, got %+v", guards)
	}

	// 3. BuildContextPacket: case-insensitive exact match, ZERO mobile/staging leak
	pkt, err := st.BuildContextPacket("processOrder", "ALPHA-SVC", 1500)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range pkt.Notes {
		if n.Project != "alpha-svc" {
			t.Fatalf("context note leak: %+v", n)
		}
	}
	for _, s := range pkt.CodeSymbols {
		if s.Project != "alpha-svc" {
			t.Fatalf("context symbol leak: %+v", s)
		}
	}

	// 4. BlastRadiusScoped: exact alpha-svc ONLY (callers + related_tests)
	br, err := st.BlastRadiusScoped("processOrder", "alpha-svc")
	if err != nil {
		t.Fatal(err)
	}
	if len(br.MatchedNodes) != 1 || br.MatchedNodes[0].Project != "alpha-svc" {
		t.Fatalf("blast matched_nodes leak: %+v", br.MatchedNodes)
	}
	for _, c := range br.Callers {
		if c.Project != "alpha-svc" {
			t.Fatalf("blast caller leak: %+v", c)
		}
	}
	for _, rt := range br.RelatedTests {
		if strings.Contains(rt, "alpha-svc-mobile") || strings.Contains(rt, "staging-alpha-svc") {
			t.Fatalf("blast related_tests leak: %s", rt)
		}
	}

	// 5. Blueprint layers & tours: exact alpha-svc ONLY
	layers, tours, err := st.ListBlueprint("alpha-svc")
	if err != nil {
		t.Fatal(err)
	}
	if len(layers) != 1 || layers[0].Project != "alpha-svc" || len(tours) != 1 || tours[0].Project != "alpha-svc" {
		t.Fatalf("blueprint prefix collision leak: layers=%+v tours=%+v", layers, tours)
	}

	// 6. QuickSearch: exact alpha-svc ONLY
	sr, err := st.QuickSearch(filepath.Join(tmp, "vault"), "processOrder", "alpha-svc")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range sr.Notes {
		if n.Project != "alpha-svc" {
			t.Fatalf("QuickSearch note leak: %+v", n)
		}
	}
	for _, c := range sr.CodeSymbols {
		if c.Project != "alpha-svc" {
			t.Fatalf("QuickSearch symbol leak: %+v", c)
		}
	}
}

func TestHardTokenBudgetCapAndUnicodeTruncation(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.Open(filepath.Join(tmp, "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Insert oversized directive & guardrail containing multi-byte UTF-8 (emoji + Japanese + Indonesian)
	giantUnicode := strings.Repeat("🔒 Validasi pembayaran 日本語チェック transaksi aman. ", 80)
	_, _ = st.SaveDirective("alpha-svc", "security", "Giant Security Rule", giantUnicode, "user")

	notePath := filepath.Join(tmp, "vault", "huge.md")
	_ = st.ReplaceFileIndex(notePath, "vault", "u1",
		[]store.Node{
			{ID: "note:huge.md", Kind: "note", Name: "huge", Title: "Huge Payment Spec", Project: "alpha-svc", Path: notePath, LineStart: 1, LineEnd: 50, Summary: giantUnicode, Body: giantUnicode, Status: "Active"},
		},
		nil,
		[]store.Guardrail{
			{Project: "alpha-svc", SourcePath: notePath, Title: "Giant Guardrail", Body: giantUnicode},
		},
	)

	for _, budget := range []int{250, 500, 1200} {
		pkt, err := st.BuildContextPacket("payment", "alpha-svc", budget)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(pkt)
		if err != nil {
			t.Fatal(err)
		}
		if !utf8.Valid(raw) {
			t.Fatalf("budget %d produced invalid UTF-8 JSON", budget)
		}
		measured := store.EstimateTokens(string(raw))
		if measured > budget {
			t.Fatalf("budget=%d violated: measured=%d tokens (estimated=%d, rawLen=%d)", budget, measured, pkt.EstimatedTokens, len(raw))
		}
		if pkt.EstimatedTokens > budget {
			t.Fatalf("budget=%d violated by EstimatedTokens=%d", budget, pkt.EstimatedTokens)
		}
	}

	// Direct UTF-8 safety test on TruncateUTF8
	sample := "🔐日本語テスト🎉Payment"
	for maxB := 1; maxB <= len(sample)+4; maxB++ {
		out := store.TruncateUTF8(sample, maxB)
		if !utf8.ValidString(out) {
			t.Fatalf("TruncateUTF8(%d) broke UTF-8: %q", maxB, out)
		}
		if len(out) > maxB {
			t.Fatalf("TruncateUTF8(%d) exceeded byte cap: len=%d (%q)", maxB, len(out), out)
		}
	}
}
