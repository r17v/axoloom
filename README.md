<p align="center">
  <img src="assets/brand/axoloom-horizontal.svg" alt="Axoloom" width="320">
</p>

<p align="center">
  <strong>Local Markdown Vault, Live Polyglot Code-Graph, and Token-Lean MCP Brain for AI Coding Agents.</strong>
</p>

<p align="center">
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-Apache_2.0-5C45B9.svg" alt="Apache 2.0 License"></a>
  <a href="https://github.com/r17v/axoloom/actions"><img src="https://img.shields.io/badge/Go-1.26%2B_Pure_Zero--CGo-00ADD8.svg" alt="Pure Go Zero CGo"></a>
  <img src="https://img.shields.io/badge/SQLite-FTS5_WAL-0f172a.svg" alt="SQLite FTS5 WAL">
  <img src="https://img.shields.io/badge/MCP-14_Tools_%2B_Resources_%2B_Prompts-d97706.svg" alt="MCP Server">
</p>

`axoloom` is a single-binary, pure-Go (`CGO_ENABLED=0`) knowledge engine backed by SQLite FTS5. It weaves your local Markdown notes (`[[WikiLinks]]`, YAML frontmatter, `.canvas` whiteboards, `.base` Kanban views, PDF documents, and `[!important]` project guardrails) directly into your live codebase AST graph (functions, classes, HTTP routes, ORM schemas, SQL tables, callers, and unit tests).

Instead of dumping 40,000+ tokens of blind `grep` reads into every AI prompt, coding agents query Axoloom over **Model Context Protocol (MCP)** or **CLI** and receive a focused, 3-hop context packet (`<= 1,500 tokens`, typically `20x-30x` smaller than raw files) in milliseconds.

Zero Electron. Zero cloud dependencies. Zero telemetry. Runs natively on **macOS**, **Linux**, **Windows**, and **Android / HarmonyOS via Termux (`arm64`)**.

---

## Why Axoloom?

1. **Eliminate Context Amnesia & Token Waste:** Agents call `axoloom_session_boot` at session start and `axoloom_context` per task. Axoloom returns standing user directives, permanent project guardrails, and exact `file:line` symbol locations without loading whole files.
2. **Surgical Symbol & Note Inspection:** With `axoloom_read_symbol` and `axoloom_blast_radius`, an agent reads only the 40 lines of `CaptureOrderCharge` plus its upstream callers, unit tests, and linked architecture specs instead of reading a 3,000-line file.
3. **Notes Woven to Live Code & Drift Radar:** When a Markdown note or `.canvas` card references `` `CaptureOrderCharge` `` or `` `ledger_entries` ``, Axoloom links that specification to the live AST node and flags broken doc-to-code references automatically when symbols move or get renamed.
4. **Full Daily-Driver Workspace Without Electron:** Embedded web/PWA workbench (`http://127.0.0.1:7470`) with split Markdown editor, offline SVG Mermaid diagrams, Document Outline TOC, inline `[[` & `` ` `` autocomplete, screenshot paste to `Assets/`, `.base` Kanban boards, interactive JSON Canvas 1.0 whiteboards, Git unified diff + pre-commit blast radius, and an anti-SSRF Web/PDF Clipper.

---

## Quick Start

### 1. Install

**macOS / Linux / Android Termux (One-Line Installer):**

```bash
curl -fsSL https://raw.githubusercontent.com/r17v/axoloom/main/install.sh | sh
```

**With Go (`1.26+`, Zero CGo Required):**

```bash
CGO_ENABLED=0 go install github.com/r17v/axoloom/cmd/axoloom@latest
```

**Build from Source:**

```bash
git clone https://github.com/r17v/axoloom.git
cd axoloom
CGO_ENABLED=0 go build -o axoloom ./cmd/axoloom
```

### 2. Try the Included Demo Workspace in 5 Seconds

```bash
./axoloom init --dir ./examples/acme-platform --vault ./examples/acme-platform/vault --repo ./examples/acme-platform/services/checkout
./axoloom serve --dir ./examples/acme-platform --addr 127.0.0.1:7470
```

Open `http://127.0.0.1:7470` in any browser to explore the live Connectome, Reader, Kanban Bases, JSON Canvas, and MCP packet simulator.

### 3. Initialize Your Own Projects & Wire All AI Agents

```bash
# Single repository (docs + code together)
axoloom init .

# Dedicated Markdown vault + multiple code repositories
axoloom init --dir ~ --vault ~/NotesVault --repo ~/api-server --repo ~/web-client

# Auto-register Axoloom MCP across project files AND global AI clients
# (Claude Desktop, Claude Code, Cursor, Antigravity, Gemini CLI, Codex CLI, OpenCode)
axoloom harness sync --dir ~ --global
```

---

## Model Context Protocol (MCP) Server

Axoloom implements the full MCP `stdio` specification (**14 Tools**, **4 Resources**, and **2 Slash Prompts**) with automatic incremental SHA-256 re-indexing during long coding sessions so agents always see edits made seconds ago.

```json
{
  "mcpServers": {
    "axoloom": {
      "command": "axoloom",
      "args": ["mcp", "--dir", "/path/to/workspace"]
    }
  }
}
```

### 14 Exposed MCP Tools

| Tool | Purpose |
| :--- | :--- |
| `axoloom_session_boot` | Load standing user directives, project guardrails, active `.base`/`.canvas` board status, device handoffs, and uncommitted Git drift at session start. |
| `axoloom_context` | Fetch a token-budgeted 3-hop context packet (`<= 1,500 tokens`) combining BM25-ranked notes, backlinks, and woven AST symbols with measured compression ratio. |
| `axoloom_read_symbol` | Read the exact line-numbered source code of a single function, method, route, or type along with its callers, tests, and linked specs. |
| `axoloom_read_note` | Read the full Markdown (or extracted PDF text) of any vault note with its guardrails, backlinks, and linked code symbols. |
| `axoloom_blast_radius` | Trace upstream callers, importers, related unit test files, and linked Markdown notes before refactoring a symbol or file. |
| `axoloom_diff_impact` | Compute pre-commit blast radius across all uncommitted Git files (modified symbols, callers, tests to run, and linked vault specs). |
| `axoloom_drift_radar` | Detect uncommitted Git changes, broken Markdown-to-code symbol references, and untested critical handlers. |
| `axoloom_trace_path` | Find the shortest synaptic path connecting two notes, functions, HTTP endpoints, or SQL tables. |
| `axoloom_architecture_map` | Retrieve synthesized 5-layer architectural blueprints (`L1 Intent` to `L5 Verification`) and guided execution walkthroughs. |
| `axoloom_remember` | Persist a user preference, architectural constraint, or correction so every AI harness enforces it automatically across sessions. |
| `axoloom_upsert_note` | Create or update a Markdown specification note inside the vault and weave its links into the live graph immediately. |
| `axoloom_update_spec_status` | Update a vault specification's YAML `status` (`Planned`, `In Progress`, `Active`, `Completed`) from agent workflows. |
| `axoloom_handoff_write` | Write a conflict-free session checkpoint to a dedicated per-device channel (`.axoloom/handoff/<device>.md`). |
| `axoloom_guard_audit` | Scan workspace files for leaked credentials, hardcoded user paths, missing `:focus-visible` states, and prose cliches. |

### MCP Resources & Prompts

- **Resources (`resources/read`):** `axoloom://boot`, `axoloom://guardrails`, `axoloom://drift`, `axoloom://projects`
- **Prompts (`prompts/get`):** `/axoloom-boot` (project-locked session bootstrap) and `/axoloom-precommit-review` (uncommitted diff impact & test checklist)

---

## Polyglot Code, ORM & Document Support

All parsers run 100% offline in pure Go (`0` external language servers, `0` Vision API calls):

- **Languages & Routes:** Go (`go/ast`), TypeScript / JavaScript / React / NestJS (`@Controller`, `@Get`, `app.post`, components, hooks, class methods), Python / FastAPI / Flask, Dart / Flutter, and raw `.sql` DDL/queries.
- **ORM Schema Lineage:** Prisma (`schema.prisma`), Drizzle (`pgTable`, `mysqlTable`, `sqliteTable`), TypeORM (`@Entity`), and SQLAlchemy (`__tablename__`).
- **Vault Artifacts:** Standard Markdown (`.md`), JSON Canvas 1.0 (`.canvas`), declarative Bases (`.base`), pure-Go `.pdf` text extraction, and anti-SSRF HTML/PDF Web Clipping (`axoloom clip <url>`).

---

## Security Architecture

Axoloom is designed for local sovereignty over sensitive proprietary codebases:

- **DNS Rebinding & CSRF Protection:** Strict `Host` header validation (`127.0.0.1` / `localhost` / `[::1]`), `Sec-Fetch-Site: cross-site` rejection, and `Content-Security-Policy: default-src 'self'`.
- **Browser Extension Isolation:** Optional Manifest V3 Web Clipper (`extensions/chrome-clipper`) is restricted strictly to `/api/v1/clip` and `/api/v1/meta`; browser extensions cannot read vault notes or source code.
- **Symlink & Path Traversal Guards:** Every note, asset, canvas, code, and MCP path resolves `filepath.EvalSymlinks` to prevent escaping configured roots.
- **Anti-SSRF Clipper & Bounded PDF Reader:** Blocks loopback, RFC1918 private, and link-local cloud metadata IPs on both initial connections and HTTP redirects, with bounded `zlib` stream decompression.

---

## CLI Reference

```bash
axoloom init     [--dir <path>] [--vault <path>] [--repo <path>...]
axoloom index    [--dir <path>] [--vault <path>] [--repo <path>...]
axoloom serve    [--dir <path>] [--addr 127.0.0.1:7470]
axoloom mcp      [--dir <path>]
axoloom harness  [status|sync] [--dir <path>] [--global] [--json]
axoloom boot     [--dir <path>] [--project <name>] [--json] [query]
axoloom context  [--dir <path>] [--project <name>] [--budget 1500] <query>
axoloom blast    [--dir <path>] [--json] <symbol-or-file>
axoloom drift    [--dir <path>] [--project <name>] [--json]
axoloom remember [--dir <path>] [--scope global|<project>] <title> <body>
axoloom clip     [--dir <path>] [--folder Inbox] <url-or-pdf>
axoloom handoff  [--dir <path>] <device> <summary>
axoloom guard    [--json] [path]
axoloom stats    [--dir <path>] [--json]
```

---

## License

Licensed under the [Apache License, Version 2.0](./LICENSE). Third-party font and library attributions are listed in [THIRD_PARTY_NOTICES.md](./THIRD_PARTY_NOTICES.md).
