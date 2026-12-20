package store_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/r17v/axoloom/internal/store"
)

func TestSchemaVersionAndFTSDedupe(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "index.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	// Verify PRAGMA user_version == 2
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer rawDB.Close()
	var ver int
	if err := rawDB.QueryRow(`PRAGMA user_version`).Scan(&ver); err != nil {
		t.Fatal(err)
	}
	if ver != 2 {
		t.Fatalf("expected PRAGMA user_version=2, got %d", ver)
	}

	// Shared node_id across two files must not create orphan duplicate rows in nodes_fts
	shared := store.Node{
		ID: "endpoint:acme:/api/health", Kind: "endpoint", Name: "/api/health",
		Title: "GET /api/health", Project: "acme", Path: "/tmp/a.go", LineStart: 1, LineEnd: 5, Summary: "health endpoint",
	}
	if err := st.ReplaceFileIndex("/tmp/a.go", "code:acme", "h1", []store.Node{shared}, nil, nil); err != nil {
		t.Fatal(err)
	}
	sharedB := shared
	sharedB.Path = "/tmp/b.go"
	if err := st.ReplaceFileIndex("/tmp/b.go", "code:acme", "h2", []store.Node{sharedB}, nil, nil); err != nil {
		t.Fatal(err)
	}
	var ftsCnt int
	if err := rawDB.QueryRow(`SELECT COUNT(*) FROM nodes_fts WHERE node_id = ?`, shared.ID).Scan(&ftsCnt); err != nil {
		t.Fatal(err)
	}
	if ftsCnt != 1 {
		t.Fatalf("expected 1 nodes_fts row for shared node_id, got %d", ftsCnt)
	}
	if err := st.DeleteFileIndex("/tmp/b.go"); err != nil {
		t.Fatal(err)
	}
	if err := rawDB.QueryRow(`SELECT COUNT(*) FROM nodes_fts WHERE node_id = ?`, shared.ID).Scan(&ftsCnt); err != nil {
		t.Fatal(err)
	}
	if ftsCnt != 0 {
		t.Fatalf("expected 0 nodes_fts rows after DeleteFileIndex, got %d", ftsCnt)
	}
	_ = st.Close()

	// Re-open on already-migrated DB should succeed cleanly
	st2, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("re-open migrated db failed: %v", err)
	}
	_ = st2.Close()
}

func TestInDBSemanticRankingWithoutDiskRead(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.Open(filepath.Join(tmp, "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	missingPath := filepath.Join(tmp, "does-not-exist.go")
	if err := st.ReplaceFileIndex(missingPath, "code:acme", "h1", []store.Node{
		{
			ID: "function:acme:orders.go:ReconcileLedger:10", Kind: "function",
			Name: "ReconcileLedger", Title: "func ReconcileLedger", Project: "acme",
			Path: missingPath, LineStart: 10, LineEnd: 40,
			Summary: "reconcile invoice ledger settlement", Body: "idempotent retry settlement",
		},
		{
			ID: "function:acme:helper.go:ExactTarget:1", Kind: "function",
			Name: "ExactTarget", Title: "func ExactTarget", Project: "acme",
			Path: missingPath, LineStart: 1, LineEnd: 5,
			Summary: "exact match anchor",
		},
	}, nil, nil); err != nil {
		t.Fatal(err)
	}

	pkt, err := st.BuildContextPacket("reconcile invoice settlement", "acme", 1500)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range pkt.CodeSymbols {
		if s.Name == "ReconcileLedger" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected in-DB match ReconcileLedger without file on disk, got %+v", pkt.CodeSymbols)
	}
}

func TestBiTemporalDirectivesEpisodesAndStaleRadar(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "index.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	r1, err := st.SaveDirectiveEx(store.DirectiveInput{
		Scope: "acme", Category: "architecture", Kind: "project_fact",
		Title: "Money Storage Format", Body: "Store amounts in integer cents.", Source: "test",
		EvidencePaths: "internal/billing/money.go",
	})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := st.SaveDirectiveEx(store.DirectiveInput{
		Scope: "acme", Category: "architecture", Kind: "project_fact",
		Title: "Money Storage Format", Body: "Store amounts as bigint minor units with currency code.", Source: "test",
		EvidencePaths: "internal/billing/money.go",
	})
	if err != nil {
		t.Fatal(err)
	}
	if r2.SupersededID != r1.Directive.ID {
		t.Fatalf("expected superseded_id=%d, got %d", r1.Directive.ID, r2.SupersededID)
	}
	active, _ := st.ListDirectives("acme")
	for _, d := range active {
		if d.ID == r1.Directive.ID {
			t.Fatalf("superseded directive #%d must not appear in ListDirectives", r1.Directive.ID)
		}
	}
	superseded, _ := st.ListDirectivesByStatus("acme", "superseded")
	if len(superseded) != 1 || superseded[0].SupersededBy != r2.Directive.ID {
		t.Fatalf("unexpected superseded list: %+v", superseded)
	}

	// Candidate approval flow
	cand, err := st.SaveDirectiveEx(store.DirectiveInput{
		Scope: "acme", Category: "workflow", Status: "candidate",
		Title: "Run Vet Quietly", Body: "Run go vet before committing.", Source: "reflect",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.ApproveDirective(cand.Directive.ID, "rule"); err != nil {
		t.Fatal(err)
	}
	cands, _ := st.ListDirectivesByStatus("acme", "candidate")
	if len(cands) != 0 {
		t.Fatalf("expected 0 pending candidates after approval, got %+v", cands)
	}

	// Record & search episodes + similar corrections
	_, err = st.RecordEpisode(store.Episode{
		Project: "acme", Device: "dev-a", Kind: "correction",
		Task: "Fix retry bug", UserCorrection: "always use parameterized sql queries",
		Solution: "replaced fmt.Sprintf query with placeholders",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.RecordEpisode(store.Episode{
		Project: "acme", Device: "dev-a", Kind: "correction",
		Task: "Fix search filter", UserCorrection: "always use parameterized sql queries for filters",
		Solution: "bound parameters via placeholders",
	})
	if err != nil {
		t.Fatal(err)
	}
	eps, err := st.SearchEpisodes("parameterized sql", "acme", "correction", 7, 5)
	if err != nil || len(eps) != 2 {
		t.Fatalf("expected 2 episodes, got %d (err=%v)", len(eps), err)
	}
	matches, err := st.FindSimilarCorrections("acme", "parameterized sql queries", 5)
	if err != nil || len(matches) != 2 {
		t.Fatalf("expected 2 similar corrections, got %d (err=%v)", len(matches), err)
	}

	// Unused >60d stale memory detection
	oldTS := time.Now().UTC().AddDate(0, 0, -75).Format(time.RFC3339)
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = rawDB.Exec(`UPDATE directives SET valid_from = ?, updated_at = ?, hit_count = 0 WHERE id = ?`, oldTS, oldTS, r2.Directive.ID)
	_ = rawDB.Close()

	// Ensure tmp repo dir exists without git
	_ = os.MkdirAll(filepath.Join(tmp, "acme"), 0o755)
	rep, err := st.ComputeDriftReport([]string{filepath.Join(tmp, "acme")}, "acme")
	if err != nil {
		t.Fatal(err)
	}
	foundStale := false
	for _, sm := range rep.StaleMemories {
		if sm.ID == r2.Directive.ID && sm.Reason == "unused_over_60d" {
			foundStale = true
		}
	}
	if !foundStale {
		t.Fatalf("expected unused_over_60d stale memory for directive #%d, got %+v", r2.Directive.ID, rep.StaleMemories)
	}
}
