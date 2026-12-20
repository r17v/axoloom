package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/r17v/axoloom/internal/clipper"
	"github.com/r17v/axoloom/internal/gitops"
	"github.com/r17v/axoloom/internal/guard"
	"github.com/r17v/axoloom/internal/handoff"
	"github.com/r17v/axoloom/internal/harness"
	"github.com/r17v/axoloom/internal/indexer"
	"github.com/r17v/axoloom/internal/mcp"
	"github.com/r17v/axoloom/internal/memory"
	"github.com/r17v/axoloom/internal/packs"
	"github.com/r17v/axoloom/internal/store"
	"github.com/r17v/axoloom/internal/webui"
)

const version = "0.8.0"

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}
	sub := os.Args[1]
	args := os.Args[2:]

	var err error
	switch sub {
	case "init":
		err = cmdInit(args)
	case "index":
		err = cmdIndex(args)
	case "boot":
		err = cmdBoot(args)
	case "remember":
		err = cmdRemember(args)
	case "memory":
		err = cmdMemory(args)
	case "episodes":
		err = cmdEpisodes(args)
	case "reflect":
		err = cmdReflect(args)
	case "harness":
		err = cmdHarness(args)
	case "drift":
		err = cmdDrift(args)
	case "clip":
		err = cmdClip(args)
	case "context":
		err = cmdContext(args)
	case "explore":
		err = cmdExplore(args)
	case "cycles":
		err = cmdCycles(args)
	case "affected":
		err = cmdAffected(args)
	case "blast":
		err = cmdBlast(args)
	case "guard":
		err = cmdGuard(args)
	case "handoff":
		err = cmdHandoff(args)
	case "stats":
		err = cmdStats(args)
	case "serve":
		err = cmdServe(args)
	case "mcp":
		err = cmdMCP(args)
	case "version", "--version", "-v":
		fmt.Printf("axoloom v%s\n", version)
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", sub)
		printUsage()
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "axoloom %s: %v\n", sub, err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`Axoloom — Sovereign Memory, Markdown Vault & Code-Graph Brain for AI Agents

Usage:
  axoloom init     [--dir <path>] [--vault <path>] [--repo <path>...]
  axoloom index    [--dir <path>] [--vault <path>] [--repo <path>...]
  axoloom boot     [--dir <path>] [--project <name>] [--json] [query]
  axoloom remember [--dir <path>] [--scope global|<project>] [--category rule|taste|workflow|security] <title> <body>
  axoloom memory   [sync|import|export|candidates|approve|reject] [--dir <path>] [--format markdown|hermes] [--out <dir>] [--json]
  axoloom episodes [--dir <path>] [--project <name>] [--kind <k>] [--days <n>] [--limit <n>] [--json] [query]
  axoloom reflect  [--dir <path>] [--project <name>] [--device <d>] [--root-cause <t>] [--solution <t>] [--correction <t>] [--files <csv>] <task>
  axoloom harness  [status|sync] [--dir <path>] [--target <path>] [--global] [--json]
  axoloom drift    [--dir <path>] [--project <name>] [--json]
  axoloom clip     [--dir <path>] [--folder Inbox] [--project <name>] <url>
  axoloom context  [--dir <path>] [--project <name>] [--budget <tokens>] [--json] <query>
  axoloom explore  [--dir <path>] [--project <name>] [--budget <tokens>] [--json] <query>
  axoloom cycles   [--dir <path>] [--project <name>] [--json]
  axoloom affected [--dir <path>] [--project <name>] [--json] [files...]
  axoloom blast    [--dir <path>] [--project <name>] [--json] <symbol-or-file>
  axoloom guard    [--json] [path]
  axoloom handoff  [--dir <path>] <device> <summary>
  axoloom stats    [--dir <path>] [--json]
  axoloom serve    [--dir <path>] [--addr 127.0.0.1:7470] [--vault <path>] [--repo <path>...]
  axoloom mcp      [--dir <path>] [--vault <path>] [--repo <path>...]
  axoloom version
`)
}

func defaultDBPath(dir string) string {
	return filepath.Join(dir, ".axoloom", "index.db")
}

func cmdInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace root directory")
	vault := fs.String("vault", "", "Markdown vault directory")
	var repos multiFlag
	fs.Var(&repos, "repo", "Code repository directory (repeatable)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 && *dir == "." {
		*dir = fs.Arg(0)
	}
	msg, err := packs.InitWorkspace(*dir, *vault, repos)
	if err != nil {
		return err
	}
	fmt.Println(msg)
	return runIndexing(*dir, *vault, repos)
}

func cmdIndex(args []string) error {
	fs := flag.NewFlagSet("index", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory containing .axoloom")
	vault := fs.String("vault", "", "Override Markdown vault directory")
	var repos multiFlag
	fs.Var(&repos, "repo", "Override code repository directory (repeatable)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return runIndexing(*dir, *vault, repos)
}

func runIndexing(dir, vaultOverride string, reposOverride []string) error {
	t0 := time.Now()
	cfg := packs.LoadConfig(dir)
	if vaultOverride != "" {
		cfg.Vault = vaultOverride
	}
	if len(reposOverride) > 0 {
		cfg.Repos = reposOverride
	}

	st, err := store.Open(defaultDBPath(dir))
	if err != nil {
		return err
	}
	defer st.Close()

	_, _ = st.PruneMissingFiles()

	vaultChanged := 0
	if cfg.Vault != "" {
		if n, err := indexer.IndexVaultWithOptions(st, cfg.Vault, indexer.VaultIndexOptions{
			Repos:          cfg.Repos,
			ProjectAliases: cfg.ProjectAliases,
		}); err == nil {
			vaultChanged = n
		}
	}

	codeChanged := 0
	for _, r := range cfg.Repos {
		n, err := indexer.IndexCodeRepo(st, r)
		if err != nil {
			return err
		}
		codeChanged += n
	}

	if err := st.ResolveEdges(); err != nil {
		return err
	}
	indexer.SynthesizeAllBlueprints(st, cfg.Repos)
	stats, err := st.Stats()
	if err != nil {
		return err
	}
	fmt.Printf("Indexed in %s: %d notes, %d code nodes, %d edges, %d guardrails (updated %d vault + %d code files)\n",
		time.Since(t0).Round(time.Millisecond), stats.Notes, stats.CodeNodes, stats.Edges, stats.Guardrails, vaultChanged, codeChanged)
	return nil
}

func cmdContext(args []string) error {
	fs := flag.NewFlagSet("context", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	project := fs.String("project", "", "Filter by project")
	budget := fs.Int("budget", 0, "Token budget (default from config or 1500)")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if query == "" {
		return fmt.Errorf("missing query")
	}
	cfg := packs.LoadConfig(*dir)
	if *budget <= 0 {
		*budget = cfg.TokenBudget
	}

	st, err := store.Open(defaultDBPath(*dir))
	if err != nil {
		return err
	}
	defer st.Close()

	pkt, err := st.BuildContextPacket(query, *project, *budget)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(pkt)
	}

	fmt.Printf("# Axoloom Context Packet (~%d / %d tokens)\n\n", pkt.EstimatedTokens, pkt.TokenBudget)
	if len(pkt.Guardrails) > 0 {
		fmt.Println("## Active Guardrails")
		for _, g := range pkt.Guardrails {
			fmt.Printf("- [%s] %s: %s\n", g.Project, g.Title, strings.ReplaceAll(g.Body, "\n", " | "))
		}
		fmt.Println()
	}
	if len(pkt.Notes) > 0 {
		fmt.Println("## Relevant Notes")
		for _, n := range pkt.Notes {
			fmt.Printf("- **%s** (%s)\n  %s\n", n.Title, n.Path, n.Summary)
		}
		fmt.Println()
	}
	if len(pkt.CodeSymbols) > 0 {
		fmt.Println("## Linked & Matching Code Symbols")
		for _, c := range pkt.CodeSymbols {
			fmt.Printf("- `%s` [%s] %s:%d-%d\n", c.Name, c.Kind, c.Path, c.LineStart, c.LineEnd)
			if len(c.Callers) > 0 {
				fmt.Printf("  callers: %s\n", strings.Join(c.Callers, ", "))
			}
		}
	}
	return nil
}

func cmdBlast(args []string) error {
	fs := flag.NewFlagSet("blast", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	project := fs.String("project", "", "Optional project scope filter")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	target := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if target == "" {
		return fmt.Errorf("missing symbol or file target")
	}
	st, err := store.Open(defaultDBPath(*dir))
	if err != nil {
		return err
	}
	defer st.Close()

	rep, err := st.BlastRadiusScoped(target, *project)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}
	fmt.Printf("# Blast Radius: %s\n", rep.Target)
	fmt.Printf("- Matched definitions: %d\n", len(rep.MatchedNodes))
	for _, m := range rep.MatchedNodes {
		fmt.Printf("  * [%s] %s (%s:%d)\n", m.Kind, m.Name, m.Path, m.LineStart)
	}
	fmt.Printf("- Callers / references: %d\n", len(rep.Callers))
	for _, c := range rep.Callers {
		fmt.Printf("  * %s in %s:%d (%s)\n", c.Name, c.Path, c.LineStart, c.Summary)
	}
	if len(rep.RelatedTests) > 0 {
		fmt.Printf("- Related tests: %s\n", strings.Join(rep.RelatedTests, ", "))
	}
	if len(rep.LinkedNotes) > 0 {
		fmt.Printf("- Linked notes: %d\n", len(rep.LinkedNotes))
		for _, n := range rep.LinkedNotes {
			fmt.Printf("  * %s (%s)\n", n.Title, n.Path)
		}
	}
	return nil
}

func cmdGuard(args []string) error {
	fs := flag.NewFlagSet("guard", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	target := "."
	if fs.NArg() > 0 {
		target = fs.Arg(0)
	}
	rep, err := guard.AuditPath(target, nil)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
	} else if rep.OK {
		fmt.Printf("Axoloom Guard: PASS (%d files scanned, 0 findings)\n", rep.ScannedFiles)
	} else {
		fmt.Printf("Axoloom Guard: FAIL (%d findings across %d files)\n", len(rep.Findings), rep.ScannedFiles)
		for _, f := range rep.Findings {
			fmt.Printf("  [%s] %s %s:%d — %s\n", f.Severity, f.Rule, f.Path, f.Line, f.Message)
		}
	}
	if !rep.OK {
		os.Exit(1)
	}
	return nil
}

func cmdHandoff(args []string) error {
	fs := flag.NewFlagSet("handoff", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() < 2 {
		return fmt.Errorf("usage: axoloom handoff <device> <summary>")
	}
	dev := fs.Arg(0)
	summary := strings.Join(fs.Args()[1:], " ")
	p, err := handoff.WriteCheckpoint(*dir, dev, summary)
	if err != nil {
		return err
	}
	fmt.Printf("Checkpoint written to %s\n", p)
	return nil
}

func cmdStats(args []string) error {
	fs := flag.NewFlagSet("stats", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := store.Open(defaultDBPath(*dir))
	if err != nil {
		return err
	}
	defer st.Close()
	stats, err := st.Stats()
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(stats)
	}
	fmt.Printf("Files: %d | Notes: %d | Code Nodes: %d | Edges: %d | Guardrails: %d\n",
		stats.Files, stats.Notes, stats.CodeNodes, stats.Edges, stats.Guardrails)
	return nil
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	addr := fs.String("addr", "127.0.0.1:7470", "HTTP listen address")
	vault := fs.String("vault", "", "Optional Markdown vault directory")
	var repos multiFlag
	fs.Var(&repos, "repo", "Optional code repository directory (repeatable)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := packs.LoadConfig(*dir)
	if *vault != "" {
		if vAbs, err := filepath.Abs(*vault); err == nil {
			cfg.Vault = vAbs
		}
	}
	if len(repos) > 0 {
		resolved := make([]string, 0, len(repos))
		for _, r := range repos {
			if rAbs, err := filepath.Abs(r); err == nil {
				resolved = append(resolved, rAbs)
			}
		}
		cfg.Repos = resolved
	}

	st, err := store.Open(defaultDBPath(*dir))
	if err != nil {
		return err
	}
	defer st.Close()

	t0 := time.Now()
	if cfg.Vault != "" {
		_, _ = indexer.IndexVaultWithOptions(st, cfg.Vault, indexer.VaultIndexOptions{
			Repos:          cfg.Repos,
			ProjectAliases: cfg.ProjectAliases,
		})
	}
	for _, r := range cfg.Repos {
		_, _ = indexer.IndexCodeRepo(st, r)
	}
	_ = st.ResolveEdges()
	indexer.SynthesizeAllBlueprints(st, cfg.Repos)
	stats, _ := st.Stats()

	ui := &webui.Server{
		Store:       st,
		WorkDir:     *dir,
		AllowedHost: *addr,
		Config:      cfg,
	}
	ui.StartAutoWatcher(15 * time.Second)
	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           ui.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	fmt.Printf("Axoloom Workspace ready at http://%s (indexed %d notes + %d code symbols in %s)\n",
		*addr, stats.Notes, stats.CodeNodes, time.Since(t0).Round(time.Millisecond))
	return httpSrv.ListenAndServe()
}

func cmdMCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	vault := fs.String("vault", "", "Optional Markdown vault directory")
	var repos multiFlag
	fs.Var(&repos, "repo", "Optional code repository directory (repeatable)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := packs.LoadConfig(*dir)
	if *vault != "" {
		cfg.Vault = *vault
	}
	if len(repos) > 0 {
		cfg.Repos = repos
	}

	st, err := store.Open(defaultDBPath(*dir))
	if err != nil {
		return err
	}
	defer st.Close()

	// Only run blocking initial index on a brand-new empty DB; otherwise serve MCP immediately
	// and let bounded incremental ensureFreshIndex handle edits without startup lock contention.
	if stStats, serr := st.Stats(); serr == nil && stStats.Files == 0 {
		if cfg.Vault != "" {
			_, _ = indexer.IndexVaultWithOptions(st, cfg.Vault, indexer.VaultIndexOptions{
				Repos:          cfg.Repos,
				ProjectAliases: cfg.ProjectAliases,
			})
		}
		for _, r := range cfg.Repos {
			_, _ = indexer.IndexCodeRepo(st, r)
		}
		_ = st.ResolveEdges()
		indexer.SynthesizeAllBlueprints(st, cfg.Repos)
	}

	srv := &mcp.Server{
		Store:          st,
		WorkDir:        *dir,
		Vault:          cfg.Vault,
		Repos:          cfg.Repos,
		ProjectAliases: cfg.ProjectAliases,
		TokenBudget:    cfg.TokenBudget,
		MemoryDir:      cfg.MemoryDir,
		SkillsDirs:     cfg.SkillsDirs,
	}
	return srv.ServeStdio(os.Stdin, os.Stdout)
}

func cmdBoot(args []string) error {
	fs := flag.NewFlagSet("boot", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	project := fs.String("project", "", "Optional project lock")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	cfg := packs.LoadConfig(*dir)
	st, err := store.Open(defaultDBPath(*dir))
	if err != nil {
		return err
	}
	defer st.Close()

	dirs, _ := st.ListDirectives(*project)
	guards, _ := st.ListGuardrails(*project, 10)
	handoffs := handoff.ReadLatestCheckpoints(*dir, cfg.Vault)
	drift, _ := st.ComputeDriftReport(cfg.Repos, *project)
	board := st.ProjectStatusDigest(*project)
	gitStates := gitops.InspectAll(cfg.Vault, cfg.Repos)

	if *asJSON {
		payload := map[string]any{
			"project":       *project,
			"directives":    dirs,
			"guardrails":    guards,
			"project_board": board,
			"git_repos":     gitStates,
			"handoffs":      handoffs,
			"dirty_files":   drift.DirtyFiles,
			"broken_docs":   drift.BrokenSynapses,
		}
		if query != "" {
			if pkt, perr := st.BuildContextPacket(query, *project, cfg.TokenBudget); perr == nil {
				payload["context"] = pkt
			}
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(payload)
	}

	fmt.Printf("# Axoloom Session Boot")
	if *project != "" {
		fmt.Printf(" [Project Lock: %s]", *project)
	}
	fmt.Print("\n\n")

	if len(dirs) > 0 {
		fmt.Println("## Standing Directives")
		for _, d := range dirs {
			fmt.Printf("- [%s / %s] **%s**: %s\n", d.Scope, d.Category, d.Title, d.Body)
		}
		fmt.Println()
	}
	if len(guards) > 0 {
		fmt.Println("## Permanent Project Guardrails")
		for _, g := range guards {
			fmt.Printf("- [%s] **%s**: %s\n", g.Project, g.Title, strings.ReplaceAll(g.Body, "\n", " | "))
		}
		fmt.Println()
	}
	if len(board) > 0 {
		fmt.Println("## Active Specs & Visual Canvases")
		for i, item := range board {
			if i >= 8 {
				break
			}
			fmt.Printf("- [%s / %s] **%s** (%s)\n", item["kind"], item["status"], item["title"], item["project"])
		}
		fmt.Println()
	}
	if len(drift.DirtyFiles) > 0 || len(drift.BrokenSynapses) > 0 {
		fmt.Printf("## Live Git & Doc Drift (%d dirty files, %d stale doc refs)\n", len(drift.DirtyFiles), len(drift.BrokenSynapses))
		for i, df := range drift.DirtyFiles {
			if i >= 8 {
				break
			}
			fmt.Printf("- [Git %s] %s/%s\n", df.Status, df.Project, df.RelPath)
		}
		for i, bs := range drift.BrokenSynapses {
			if i >= 6 {
				break
			}
			fmt.Printf("- [Stale Doc] %s references missing `%s`\n", bs.NoteTitle, bs.Missing)
		}
		fmt.Println()
	}
	if len(handoffs) > 0 {
		fmt.Println("## Latest Device Handoffs")
		for _, h := range handoffs {
			firstLine := strings.Split(h.Latest, "\n")[0]
			fmt.Printf("- **%s**: %s\n", h.Channel, firstLine)
		}
		fmt.Println()
	}
	if query != "" {
		if pkt, perr := st.BuildContextPacket(query, *project, cfg.TokenBudget); perr == nil {
			fmt.Printf("## 3-Hop Context Packet (~%d tokens)\n", pkt.EstimatedTokens)
			for _, n := range pkt.Notes {
				fmt.Printf("- [Note] **%s** (%s)\n", n.Title, n.Path)
			}
			for _, c := range pkt.CodeSymbols {
				fmt.Printf("- [%s] `%s` (%s:%d)\n", c.Kind, c.Name, c.Path, c.LineStart)
			}
		}
	}
	return nil
}

func cmdRemember(args []string) error {
	fs := flag.NewFlagSet("remember", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	scope := fs.String("scope", "global", "Directive scope ('global' or project name)")
	cat := fs.String("category", "rule", "Category: soul, architecture, workflow, security, taste")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() < 2 {
		return fmt.Errorf("usage: axoloom remember [--scope global] [--category rule] <title> <body>")
	}
	title := fs.Arg(0)
	body := strings.Join(fs.Args()[1:], " ")
	st, err := store.Open(defaultDBPath(*dir))
	if err != nil {
		return err
	}
	defer st.Close()

	d, err := st.SaveDirective(*scope, *cat, title, body, "cli")
	if err != nil {
		return err
	}
	fmt.Printf("Saved directive #%d [%s / %s]: %s\n", d.ID, d.Scope, d.Category, d.Title)
	return nil
}

func cmdHarness(args []string) error {
	mode := "status"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		mode = args[0]
		args = args[1:]
	}
	fs := flag.NewFlagSet("harness", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Axoloom workspace directory")
	target := fs.String("target", "", "Target directory to inspect or sync (defaults to --dir)")
	global := fs.Bool("global", false, "Also register axoloom MCP in user-level desktop & CLI AI clients")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	st, err := store.Open(defaultDBPath(*dir))
	if err != nil {
		return err
	}
	defer st.Close()

	dirs, _ := st.ListDirectives("")
	projects, _ := st.ProjectSummaries()

	var rep harness.SyncReport
	if mode == "sync" {
		rep, err = harness.SyncWorkspace(*dir, *target, dirs, projects)
		if err != nil {
			return err
		}
		if *global {
			if gUpdated, gErr := harness.SyncGlobalHarnesses(*dir); gErr == nil {
				rep.UpdatedFiles = append(rep.UpdatedFiles, gUpdated...)
			}
		}
	} else {
		rep = harness.InspectHarnesses(*dir, *target, dirs, projects)
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}
	fmt.Printf("Axoloom Universal Harness %s (target: %s)\n", strings.ToUpper(mode), rep.TargetDir)
	for _, a := range rep.Adapters {
		det := "ready"
		if a.Detected {
			det = "detected"
		}
		syncLabel := "pending"
		if a.Synced {
			syncLabel = "synced"
		}
		fmt.Printf("- %-30s [%s / %s] -> %s\n", a.Name, det, syncLabel, a.BootstrapFile)
	}
	if len(rep.UpdatedFiles) > 0 {
		fmt.Printf("Updated %d files: %s\n", len(rep.UpdatedFiles), strings.Join(rep.UpdatedFiles, ", "))
	}
	return nil
}

func cmdDrift(args []string) error {
	fs := flag.NewFlagSet("drift", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	project := fs.String("project", "", "Filter by project")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := packs.LoadConfig(*dir)
	st, err := store.Open(defaultDBPath(*dir))
	if err != nil {
		return err
	}
	defer st.Close()

	rep, err := st.ComputeDriftReport(cfg.Repos, *project)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}
	fmt.Printf("Dirty Git files: %d | Broken doc synapses: %d | Untested critical handlers: %d\n",
		len(rep.DirtyFiles), len(rep.BrokenSynapses), len(rep.UnguardedCritical))
	return nil
}

func cmdClip(args []string) error {
	fs := flag.NewFlagSet("clip", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	folder := fs.String("folder", "Inbox", "Relative destination folder inside vault")
	project := fs.String("project", "", "Optional project tag")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return fmt.Errorf("usage: axoloom clip [--folder Inbox] [--project <name>] <url-or-pdf-path>")
	}
	rawTarget := fs.Arg(0)
	cfg := packs.LoadConfig(*dir)

	var res clipper.ClipResult
	var err error
	if !strings.HasPrefix(strings.ToLower(rawTarget), "http://") && !strings.HasPrefix(strings.ToLower(rawTarget), "https://") {
		rawPDF, rerr := os.ReadFile(rawTarget)
		if rerr != nil {
			return fmt.Errorf("failed to read local file %s: %w", rawTarget, rerr)
		}
		res, err = clipper.ConvertPDFBytesToClip(rawPDF, filepath.Base(rawTarget))
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, err = clipper.FetchAndConvertURL(ctx, rawTarget)
	}
	if err != nil {
		return err
	}

	absVault, err := filepath.Abs(cfg.Vault)
	if err != nil {
		return err
	}
	cleanFolder := filepath.Clean(strings.TrimPrefix(filepath.FromSlash(strings.TrimSpace(*folder)), string(filepath.Separator)))
	if cleanFolder == ".." || strings.HasPrefix(cleanFolder, ".."+string(filepath.Separator)) {
		return fmt.Errorf("invalid destination folder %q", *folder)
	}
	destFolder := filepath.Join(absVault, cleanFolder)
	relCheck, rerr := filepath.Rel(absVault, destFolder)
	if rerr != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return fmt.Errorf("destination folder escapes vault root")
	}
	if err := os.MkdirAll(destFolder, 0o755); err != nil {
		return err
	}
	destFile := filepath.Join(destFolder, clipper.SafeFilenameFromTitle(res.Title))
	md := clipper.BuildVaultNoteMarkdown(res, *project, nil)
	if err := os.WriteFile(destFile, []byte(md), 0o644); err != nil {
		return err
	}

	st, err := store.Open(defaultDBPath(*dir))
	if err == nil {
		defer st.Close()
		_, _ = indexer.IndexVaultWithOptions(st, cfg.Vault, indexer.VaultIndexOptions{
			Repos:          cfg.Repos,
			ProjectAliases: cfg.ProjectAliases,
		})
		_ = st.ResolveEdges()
	}
	fmt.Printf("Clipped %q -> %s\n", res.Title, destFile)
	return nil
}

func cmdExplore(args []string) error {
	fs := flag.NewFlagSet("explore", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	project := fs.String("project", "", "Filter by project")
	budget := fs.Int("budget", 1500, "Estimated final-output token cap (~4 chars/token)")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if query == "" {
		return fmt.Errorf("missing query")
	}
	cfg := packs.LoadConfig(*dir)
	st, err := store.Open(defaultDBPath(*dir))
	if err != nil {
		return err
	}
	defer st.Close()

	srv := &mcp.Server{
		Store:          st,
		WorkDir:        *dir,
		Vault:          cfg.Vault,
		Repos:          cfg.Repos,
		ProjectAliases: cfg.ProjectAliases,
		TokenBudget:    *budget,
	}
	raw, isErr := srv.ExecuteTool("axoloom_explore", map[string]any{
		"query":         query,
		"project":       *project,
		"budget_tokens": *budget,
	})
	if isErr {
		return fmt.Errorf("%s", raw)
	}
	if *asJSON {
		fmt.Println(raw)
		return nil
	}
	var res struct {
		Guardrails []store.Guardrail `json:"guardrails"`
		Notes      []store.NoteHit   `json:"notes"`
		CodeSource []struct {
			Symbol    string   `json:"symbol"`
			Path      string   `json:"path"`
			LineStart int      `json:"line_start"`
			LineEnd   int      `json:"line_end"`
			Callers   []string `json:"callers"`
			Code      string   `json:"code"`
		} `json:"code_source"`
	}
	_ = json.Unmarshal([]byte(raw), &res)
	fmt.Printf("# Axoloom Explore: %s\n\n", query)
	for _, g := range res.Guardrails {
		fmt.Printf("> [!important] [%s] %s: %s\n", g.Project, g.Title, strings.ReplaceAll(g.Body, "\n", " "))
	}
	if len(res.Notes) > 0 {
		fmt.Println("\n## Linked Vault Notes")
		for _, n := range res.Notes {
			fmt.Printf("- **%s** (%s)\n", n.Title, n.Path)
		}
	}
	if len(res.CodeSource) > 0 {
		fmt.Println("\n## Verbatim Source")
		for _, c := range res.CodeSource {
			fmt.Printf("\n### `%s` (%s:%d-%d)\n", c.Symbol, c.Path, c.LineStart, c.LineEnd)
			if len(c.Callers) > 0 {
				fmt.Printf("Callers: %s\n", strings.Join(c.Callers, ", "))
			}
			fmt.Print(c.Code)
		}
	}
	return nil
}

func cmdCycles(args []string) error {
	fs := flag.NewFlagSet("cycles", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	project := fs.String("project", "", "Optional project filter")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := store.Open(defaultDBPath(*dir))
	if err != nil {
		return err
	}
	defer st.Close()

	cycles, err := st.FindImportCycles(*project)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{"count": len(cycles), "cycles": cycles})
	} else if len(cycles) == 0 {
		fmt.Println("No circular imports detected.")
	} else {
		fmt.Printf("Detected %d circular import cycle(s):\n", len(cycles))
		for i, c := range cycles {
			fmt.Printf("  %d. [%s] %s\n", i+1, c.Project, strings.Join(c.Files, " -> "))
		}
	}
	if len(cycles) > 0 {
		os.Exit(1)
	}
	return nil
}

func cmdAffected(args []string) error {
	fs := flag.NewFlagSet("affected", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	project := fs.String("project", "", "Optional project filter")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := packs.LoadConfig(*dir)
	changed := fs.Args()
	if len(changed) == 0 {
		states := gitops.InspectAll(cfg.Vault, cfg.Repos)
		projLow := strings.ToLower(strings.TrimSpace(*project))
		for _, gs := range states {
			if gs.Kind == "vault" {
				continue
			}
			if projLow != "" && !strings.EqualFold(strings.TrimSpace(gs.Name), projLow) {
				continue
			}
			for _, ch := range gs.Changes {
				changed = append(changed, ch.RelPath)
			}
		}
	}
	st, err := store.Open(defaultDBPath(*dir))
	if err != nil {
		return err
	}
	defer st.Close()

	rep, err := st.FindAffectedTests(*project, changed)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}
	if len(rep.Tests) == 0 {
		fmt.Printf("No affected test files found for %d changed path(s).\n", len(rep.ChangedFiles))
		return nil
	}
	fmt.Printf("Affected tests (%d) for %d changed file(s):\n", len(rep.Tests), len(rep.ChangedFiles))
	for _, t := range rep.Tests {
		fmt.Printf("  [hop %d | %s] %s (%s)\n", t.Hops, t.Project, t.Path, t.Via)
	}
	return nil
}

func cmdMemory(args []string) error {
	action := "sync"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		action = strings.ToLower(strings.TrimSpace(args[0]))
		args = args[1:]
	}
	fs := flag.NewFlagSet("memory", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	format := fs.String("format", "markdown", "Export format: markdown or hermes")
	outDir := fs.String("out", "", "Override target memory directory")
	idFlag := fs.Int64("id", 0, "Directive ID for approve/reject")
	kindFlag := fs.String("kind", "", "Optional kind override on approve")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := packs.LoadConfig(*dir)
	st, err := store.Open(defaultDBPath(*dir))
	if err != nil {
		return err
	}
	defer st.Close()

	targetDir := strings.TrimSpace(*outDir)
	if targetDir == "" {
		if strings.TrimSpace(cfg.MemoryDir) != "" {
			targetDir = cfg.MemoryDir
		} else {
			targetDir = filepath.Join(*dir, ".axoloom", "memory")
		}
	}

	switch action {
	case "sync", "export":
		var res memory.SyncResult
		if strings.EqualFold(*format, "hermes") || action == "export" && strings.EqualFold(*format, "hermes") {
			res, err = memory.ExportHermes(st, targetDir)
		} else {
			res, err = memory.SyncToMarkdown(st, targetDir)
		}
		if err != nil {
			return err
		}
		if *asJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(res)
		}
		fmt.Printf("Memory written to %s (%d files, USER=%d chars, MEMORY=%d chars)\n",
			res.Dir, len(res.FilesWritten), res.UserChars, res.MemoryChars)
		return nil

	case "import":
		n, ierr := memory.ImportFromMarkdown(st, targetDir)
		if ierr != nil {
			return ierr
		}
		if *asJSON {
			return json.NewEncoder(os.Stdout).Encode(map[string]any{"imported": n, "dir": targetDir})
		}
		fmt.Printf("Imported %d memory entry(ies) from %s\n", n, targetDir)
		return nil

	case "candidates":
		cands, cerr := st.ListDirectivesByStatus("", "candidate")
		if cerr != nil {
			return cerr
		}
		if *asJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(cands)
		}
		if len(cands) == 0 {
			fmt.Println("No pending candidate rules.")
			return nil
		}
		for _, c := range cands {
			fmt.Printf("#%d [%s / %s] **%s**: %s\n", c.ID, c.Scope, c.Category, c.Title, c.Body)
		}
		return nil

	case "approve":
		d, aerr := st.ApproveDirective(*idFlag, *kindFlag)
		if aerr != nil {
			return aerr
		}
		if *asJSON {
			return json.NewEncoder(os.Stdout).Encode(d)
		}
		fmt.Printf("Approved directive #%d [%s / %s]: %s\n", d.ID, d.Scope, d.Kind, d.Title)
		return nil

	case "reject":
		if rerr := st.ArchiveDirective(*idFlag); rerr != nil {
			return rerr
		}
		if *asJSON {
			return json.NewEncoder(os.Stdout).Encode(map[string]any{"archived_id": *idFlag})
		}
		fmt.Printf("Archived candidate directive #%d\n", *idFlag)
		return nil

	default:
		return fmt.Errorf("unknown memory action %q (expected sync|import|export|candidates|approve|reject)", action)
	}
}

func cmdEpisodes(args []string) error {
	fs := flag.NewFlagSet("episodes", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	project := fs.String("project", "", "Optional project filter")
	kind := fs.String("kind", "", "Optional kind filter: session|handoff|reflection|correction")
	days := fs.Int("days", 0, "Only include episodes from the last N days")
	limit := fs.Int("limit", 10, "Maximum episodes to return")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	st, err := store.Open(defaultDBPath(*dir))
	if err != nil {
		return err
	}
	defer st.Close()

	eps, err := st.SearchEpisodes(query, *project, *kind, *days, *limit)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(eps)
	}
	if len(eps) == 0 {
		fmt.Println("No matching episodes found.")
		return nil
	}
	for _, ep := range eps {
		fmt.Printf("#%d [%s | %s] %s | %s\n", ep.ID, ep.Kind, ep.Project, ep.CreatedAt, ep.Task)
		if ep.UserCorrection != "" {
			fmt.Printf("   correction: %s\n", ep.UserCorrection)
		}
		if ep.Solution != "" {
			fmt.Printf("   solution: %s\n", ep.Solution)
		}
	}
	return nil
}

func cmdReflect(args []string) error {
	fs := flag.NewFlagSet("reflect", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	project := fs.String("project", "", "Project scope")
	device := fs.String("device", "cli", "Device identifier")
	rootCause := fs.String("root-cause", "", "Root cause summary")
	solution := fs.String("solution", "", "Verified fix/solution")
	correction := fs.String("correction", "", "User correction signal")
	files := fs.String("files", "", "Comma-separated touched file paths")
	commitSHA := fs.String("commit", "", "Optional commit SHA")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	task := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if task == "" {
		return fmt.Errorf("usage: axoloom reflect [--project <name>] [--correction <text>] <task>")
	}
	st, err := store.Open(defaultDBPath(*dir))
	if err != nil {
		return err
	}
	defer st.Close()

	kind := "reflection"
	if strings.TrimSpace(*correction) != "" {
		kind = "correction"
	}
	ep, err := st.RecordEpisode(store.Episode{
		Project:        *project,
		Device:         *device,
		Kind:           kind,
		Task:           task,
		RootCause:      *rootCause,
		Solution:       *solution,
		UserCorrection: *correction,
		FilesTouched:   *files,
		CommitSHA:      *commitSHA,
	})
	if err != nil {
		return err
	}
	if *asJSON {
		return json.NewEncoder(os.Stdout).Encode(ep)
	}
	fmt.Printf("Recorded episode #%d [%s | %s]: %s\n", ep.ID, ep.Kind, ep.Project, ep.Task)
	return nil
}
