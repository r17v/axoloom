<p align="center">
  <img src="assets/brand/axoloom-horizontal.svg" alt="Axoloom" width="340">
</p>

<h3 align="center">
  Synaptic Context Brain Built First for AI Coding Agents.<br>
  Fast Local Markdown Vault Built for Your Personal Notes.
</h3>

<p align="center">
  <a href="https://github.com/r17v/axoloom/releases/tag/v0.7.2"><img src="https://img.shields.io/badge/Release-v0.7.2-5C45B9.svg" alt="Release v0.7.2"></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-Apache_2.0-475569.svg" alt="Apache 2.0 License"></a>
  <a href="https://github.com/r17v/axoloom/actions"><img src="https://img.shields.io/badge/Go-1.26%2B_Pure_Zero--CGo-00ADD8.svg" alt="Pure Go Zero CGo"></a>
  <a href="#language-support"><img src="https://img.shields.io/badge/Languages-22_Supported-2563EB.svg" alt="22 Languages Supported"></a>
  <a href="#model-context-protocol-mcp-reference"><img src="https://img.shields.io/badge/MCP-15_Tools_%2B_Resources_%2B_Prompts-d97706.svg" alt="MCP Server"></a>
  <img src="https://img.shields.io/badge/Desktop_%26_Termux-Zero_Electron-10b981.svg" alt="Zero Electron">
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Claude_Code-supported-6D28D9.svg" alt="Claude Code">
  <img src="https://img.shields.io/badge/Antigravity-supported-6D28D9.svg" alt="Antigravity">
  <img src="https://img.shields.io/badge/Codex_CLI-supported-6D28D9.svg" alt="Codex CLI">
  <img src="https://img.shields.io/badge/Cursor-supported-6D28D9.svg" alt="Cursor">
  <img src="https://img.shields.io/badge/OpenCode-supported-6D28D9.svg" alt="OpenCode">
  <img src="https://img.shields.io/badge/Gemini_CLI-supported-6D28D9.svg" alt="Gemini CLI">
  <img src="https://img.shields.io/badge/Hermes_%2F_CLI-supported-6D28D9.svg" alt="Hermes CLI">
</p>

<p align="center">
  <img src="assets/showcase/neural-connectome-pulse.gif" alt="Axoloom Live Neural Connectome firing continuous synaptic pulses across Markdown notes, AST functions, HTTP endpoints, and SQL tables" width="100%">
</p>
<p align="center">
  <sub><strong>Live Neural Connectome (<code>Pulse: On</code>):</strong> Continuous action potentials fire across personal Markdown notes (violet), polyglot functions (gold), HTTP routes (sky blue), and SQL tables (coral) in a single pure-Go binary.</sub>
</p>

---

## What is Axoloom?

**Axoloom** is a local-first, single-binary (`CGO_ENABLED=0`) synaptic graph and Model Context Protocol (MCP) brain backed by SQLite FTS5. It solves two daily problems in one lightweight workspace:

1. **Primary Mission: Give AI Coding Agents Grounded Architectural Memory.** Instead of burning 40,000+ tokens on blind `grep` loops and losing project rules across sessions, agents query Axoloom over MCP (`stdio`) or CLI and receive a surgical **3-hop synaptic context packet (`<= 1,500` estimated tokens at `~4 chars/token`, enforced on final serialized payload)** containing your standing directives, permanent `[!important]` guardrails, linked specs, exact `file:line` AST symbols, upstream callers, SQL table lineage, and unit tests. This lowers retrieval-related hallucination risk and trims input context size without relying on model-specific cloud services.
2. **Human Companion: Lightweight Local Markdown Vault & Graph Companion.** Keep your personal study notes, engineering journals, architecture specs, `.canvas` whiteboards, `.base` Kanban boards, PDFs, and web clips as plain local files on disk without running a heavy Electron process. Because your local Markdown notes and live code share the same synaptic graph, your AI agents automatically read *why* you made a decision without repeating prompts.

Zero Electron. Zero cloud servers. Zero telemetry. Runs 100% locally on **macOS**, **Linux**, **Windows**, and **Android / HarmonyOS via Termux (`arm64`)**.

---

## Language Support

Every language below is indexed locally in pure Go (`CGO_ENABLED=0`, zero external language servers, zero per-language setup) with cross-file import/alias resolution (`tsconfig.json`, `go.mod`, Python modules, barrel files), call graphs, HTTP route extraction, ORM table lineage, circular-import detection, and affected-test mapping:

<p align="center">
  <img src="assets/languages/go.svg" width="92" height="92" alt="Go" />
  <img src="assets/languages/typescript.svg" width="92" height="92" alt="TypeScript" />
  <img src="assets/languages/javascript.svg" width="92" height="92" alt="JavaScript" />
  <img src="assets/languages/react.svg" width="92" height="92" alt="React" />
  <img src="assets/languages/python.svg" width="92" height="92" alt="Python" />
  <img src="assets/languages/rust.svg" width="92" height="92" alt="Rust" />
  <img src="assets/languages/dart.svg" width="92" height="92" alt="Dart" />
  <img src="assets/languages/php.svg" width="92" height="92" alt="PHP" />
  <img src="assets/languages/java.svg" width="92" height="92" alt="Java" />
  <img src="assets/languages/kotlin.svg" width="92" height="92" alt="Kotlin" />
  <img src="assets/languages/swift.svg" width="92" height="92" alt="Swift" />
  <img src="assets/languages/csharp.svg" width="92" height="92" alt="C#" />
  <img src="assets/languages/ruby.svg" width="92" height="92" alt="Ruby" />
  <img src="assets/languages/c.svg" width="92" height="92" alt="C" />
  <img src="assets/languages/cpp.svg" width="92" height="92" alt="C++" />
  <img src="assets/languages/vue.svg" width="92" height="92" alt="Vue" />
  <img src="assets/languages/svelte.svg" width="92" height="92" alt="Svelte" />
  <img src="assets/languages/astro.svg" width="92" height="92" alt="Astro" />
  <img src="assets/languages/sql.svg" width="92" height="92" alt="SQL" />
  <img src="assets/languages/prisma.svg" width="92" height="92" alt="Prisma" />
  <img src="assets/languages/terraform.svg" width="92" height="92" alt="Terraform" />
  <img src="assets/languages/markdown.svg" width="92" height="92" alt="Markdown" />
</p>

<sub>Full `go/ast` parsing for Go plus deep pure-Go extraction across `.ts/.tsx/.js/.jsx/.mjs`, `.py`, `.rs`, `.dart`, `.php`, `.java`, `.kt`, `.swift`, `.cs`, `.rb`, `.c/.h`, `.cpp/.cc/.hpp`, `.vue`, `.svelte`, `.astro`, `.sql`, `.prisma`, `.tf`, and Markdown / Canvas / Base / PDF vaults.</sub>

---

## 1. Built First for AI Coding Agents (MCP Brain)

<p align="center">
  <img src="assets/showcase/synaptic-architecture.svg" alt="Animated synaptic data flow from Personal Vault and Polyglot Codebase AST through Axoloom into AI Coding Agents" width="100%">
</p>

Modern coding agents (Claude Code, Cursor, Antigravity, Codex CLI, Gemini CLI, OpenCode, and Claude Desktop) fail on growing codebases for a predictable reason: they read whole files blindly, miss cross-service callers, and lose track of project constraints after context compaction.

| Capability | Raw File / Grep Agents | Agents Wired to Axoloom MCP |
| :--- | :--- | :--- |
| **Session Startup** | Cold start; re-reads giant `README` or guesses conventions | `axoloom_session_boot` loads project lock, standing directives, `[!important]` guardrails, and active Git drift |
| **Context Cost per Task** | `30,000 - 60,000` estimated tokens of full-file dumps | Enforced `<= 1,500` estimated context budget (`~4 chars/token`) via `axoloom_explore` / `axoloom_context` + cross-call SHA-256 deduplication |
| **Symbol Inspection** | Reads an entire 2,500-line file to inspect one handler | `axoloom_read_symbol` & `axoloom_explore` return exact line-numbered source + callers + tests + linked notes |
| **Refactoring Safety** | Edits shared functions or SQL columns blindly | `axoloom_blast_radius`, `axoloom_diff_impact`, `axoloom cycles`, and `axoloom affected` map callers, cycles, tables, and unit tests before commit |
| **Cross-Harness Learning** | Corrections stay trapped inside one chat thread | `axoloom_remember` persists rules once so every AI client on your machine inherits them immediately |

<p align="center">
  <img src="assets/showcase/ai-agent-mcp-hub.png" alt="Axoloom AI Agent Hub and 3-Hop Context Packet Inspector" width="100%">
</p>
<p align="center">
  <sub><strong>AI Agent Hub &amp; 3-Hop Context Packet Inspector:</strong> Preview exact token budgets, injected directives, and woven AST symbols before or during agent execution.</sub>
</p>

---

## 2. Signature Graph Intelligence & 5-Layer Cortical Blueprint

Most note graphs turn into static, unreadable hairballs the moment a project grows. Axoloom treats visualization as a live engineering instrument with **continuous nerve-pulse telemetry** and **architectural stratification**:

- **Live Neural Connectome (`Pulse: On`):** Synaptic action potentials travel continuously along curved axons so you can visually see signal flow from specification notes and journals into route handlers, domain functions, and SQL tables.
- **5-Layer Cortical Blueprint Mode:** One click reorganizes the entire graph into five deterministic architectural swimlanes:
  - **L1: Intent & Guardrails (`.md`):** Architecture specs, SOPs, personal decision logs, and `[!important]` constraints.
  - **L2: Entry Surface (`HTTP / CLI`):** REST endpoints (`@Get`, `@Post`, `http.HandleFunc`, FastAPI routes) and CLI entrypoints.
  - **L3: Core Logic (`Handlers / Services`):** Functions, classes, React components/hooks, and domain services.
  - **L4: Data & Persistence (`SQL Tables`):** Raw SQL DDL/queries plus Prisma, Drizzle, TypeORM, and SQLAlchemy table lineage.
  - **L5: Verification (`Automated Tests`):** Unit and integration test suites guarding upstream logic.
- **Guided Synaptic Walkthroughs & Path Tracer:** Step through auto-synthesized execution flows across services or compute the shortest synaptic path between any note and database table.
- **Drift Radar & Diff Blast-Radius:** Spot uncommitted Git changes, broken Markdown-to-code symbol links, and untested handlers in real time.

<p align="center">
  <img src="assets/showcase/cortical-blueprint-mode.png" alt="Axoloom 5-Layer Cortical Blueprint Mode and Guided Synaptic Walkthroughs" width="100%">
</p>
<p align="center">
  <sub><strong>5-Layer Cortical Blueprint Mode:</strong> Every note, route, service function, SQL table, and unit test stratified from <code>L1 Intent</code> down to <code>L5 Verification</code> with guided walkthrough flows.</sub>
</p>

---

## 3. Your Personal Second-Brain & Daily Note Vault

Axoloom is equally designed for quiet human thinking, study notes, personal engineering journals, and project planning:

- **Plain Local Markdown First:** Standard `.md` files with YAML frontmatter, `[[WikiLinks]]`, backlinks, Document Outline TOC, inline `[[` note autocomplete, inline `` ` `` live code-symbol autocomplete, and clipboard screenshot paste straight into `Assets/`.
- **Offline Diagrams, Whiteboards & Kanban:** Native offline SVG **Mermaid** rendering inside notes, interactive **JSON Canvas 1.0 (`.canvas`)** infinite whiteboards, and declarative **Bases (`.base`)** Kanban/table boards.
- **PDF Reader & Web Clipper:** Pure-Go `.pdf` text extraction plus `axoloom clip <url>` (and an isolated Manifest V3 Chrome extension) to clip articles, RFCs, and documentation cleanly into your vault.
- **Live Neighborhood Ego-Graph:** Every open note renders its live 2-hop neural neighborhood alongside clickable woven AST functions, SQL tables, and incoming backlinks.

<p align="center">
  <img src="assets/showcase/personal-vault-reader.png" alt="Axoloom Personal Vault Reader with Guardrails, Offline SVG Mermaid Diagram, Woven AST Symbols, and Live Ego-Graph" width="100%">
</p>
<p align="center">
  <sub><strong>Personal Vault Reader:</strong> Write personal notes, architecture specs, and Mermaid diagrams while Axoloom automatically weaves mentioned functions and SQL tables into a live ego-graph.</sub>
</p>

---

## Quick Start

### 1. Install

#### macOS (Apple Silicon `M1-M4` & Intel)

Run in **Terminal** (`zsh` / `bash`):

```bash
curl -fsSL https://raw.githubusercontent.com/r17v/axoloom/main/install.sh | sh
```

Or download the standalone binary directly from [GitHub Releases](https://github.com/r17v/axoloom/releases/latest) (`axoloom-darwin-arm64` for Apple Silicon or `axoloom-darwin-amd64` for Intel):

```bash
chmod +x ~/Downloads/axoloom-darwin-arm64
xattr -d com.apple.quarantine ~/Downloads/axoloom-darwin-arm64 2>/dev/null || true
mkdir -p ~/.local/bin && mv ~/Downloads/axoloom-darwin-arm64 ~/.local/bin/axoloom
```

#### Windows 10 / 11 (`x64` & `ARM64`)

Run in **PowerShell** (installs to `%USERPROFILE%\.local\bin\axoloom.exe`, verifies SHA-256, and adds to your User `PATH` automatically):

```powershell
irm https://raw.githubusercontent.com/r17v/axoloom/main/install.ps1 | iex
```

Or download `axoloom-windows-amd64.exe` (or `axoloom-windows-arm64.exe`) manually from [GitHub Releases](https://github.com/r17v/axoloom/releases/latest), rename it to `axoloom.exe`, and place it in any folder on your `PATH`.

#### Linux (`x86_64` & `ARM64`) & Android / HarmonyOS Termux

```bash
curl -fsSL https://raw.githubusercontent.com/r17v/axoloom/main/install.sh | sh
```

#### Build or Install via Go (`1.26+`, Zero CGo on Any OS)

```bash
CGO_ENABLED=0 go install github.com/r17v/axoloom/cmd/axoloom@latest
```

### 2. Explore the Included Polyglot Demo in 5 Seconds

```bash
./axoloom init --dir ./examples/acme-platform \
  --vault ./examples/acme-platform/vault \
  --repo ./examples/acme-platform/services/checkout \
  --repo ./examples/acme-platform/services/identity-auth \
  --repo ./examples/acme-platform/services/analytics-worker

./axoloom serve --dir ./examples/acme-platform --addr 127.0.0.1:7470
```

Open `http://127.0.0.1:7470` locally in your browser to interact with the live Neural Connectome, 5-Layer Blueprint mode, Personal Vault Reader, `.base` Kanban, `.canvas` whiteboard, and MCP Packet Inspector.

### 3. Initialize Your Own Vault & Wire All AI Agents

```bash
# Option A: Single repository (notes + code together)
axoloom init .

# Option B: Personal Markdown vault + multiple code repositories
axoloom init --dir ~ --vault ~/MyNotes --repo ~/backend-api --repo ~/mobile-app

# Auto-register Axoloom MCP across project files AND global AI clients
# (Claude Desktop, Claude Code, Cursor, Antigravity, Gemini CLI, Codex CLI, OpenCode)
axoloom harness sync --dir ~ --global
```

---

## Model Context Protocol (MCP) Reference

Axoloom implements the full MCP `stdio` specification (**15 Tools**, **4 Resources**, and **2 Slash Prompts**) with automatic incremental SHA-256 re-indexing during active sessions so agents always query fresh code and notes.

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

### 15 Exposed MCP Tools

| Tool | Purpose |
| :--- | :--- |
| `axoloom_session_boot` | Load standing user directives, project guardrails, active `.base`/`.canvas` board status, device handoffs, and uncommitted Git drift at session start. |
| `axoloom_explore` | Single-call unified codebase explorer: runs 2-hop graph crawl + inline line-numbered symbol source + related unit tests, with cross-call SHA-256 deduplication so repeated lookups never burn tokens twice. |
| `axoloom_context` | Fetch a token-budgeted 3-hop context packet (`<= 1,500 tokens`) combining BM25-ranked notes, backlinks, and woven AST symbols with measured compression ratio. |
| `axoloom_read_symbol` | Read the exact line-numbered source code of a single function, method, route, or type along with its callers, tests, and linked specs. |
| `axoloom_read_note` | Read the full Markdown (or extracted PDF text) of any vault note with its guardrails, backlinks, and linked code symbols. |
| `axoloom_blast_radius` | Trace upstream callers, importers, related unit test files, and linked Markdown notes before refactoring a symbol or file. |
| `axoloom_diff_impact` | Compute pre-commit blast radius across all uncommitted Git files (modified symbols, callers, tests to run, and linked vault specs). |
| `axoloom_drift_radar` | Detect uncommitted Git changes, broken Markdown-to-code symbol references, and untested critical handlers. |
| `axoloom_trace_path` | Find the shortest synaptic path connecting two notes, functions, HTTP endpoints, or SQL tables. |
| `axoloom_architecture_map` | Retrieve synthesized 5-layer cortical blueprints (`L1 Intent` to `L5 Verification`) and guided execution walkthroughs. |
| `axoloom_remember` | Persist a user preference, architectural constraint, or correction so every AI harness enforces it automatically across sessions. |
| `axoloom_upsert_note` | Create or update a Markdown note inside the vault and weave its links into the live graph immediately. |
| `axoloom_update_spec_status` | Update a vault note's YAML `status` (`Planned`, `In Progress`, `Active`, `Completed`) from agent workflows. |
| `axoloom_handoff_write` | Write a conflict-free session checkpoint to a dedicated per-device channel (`.axoloom/handoff/<device>.md`). |
| `axoloom_guard_audit` | Scan workspace files for leaked credentials, hardcoded user paths, missing `:focus-visible` states, and prose cliches. |

### MCP Resources & Prompts

- **Resources (`resources/read`):** `axoloom://boot`, `axoloom://guardrails`, `axoloom://drift`, `axoloom://projects`
- **Prompts (`prompts/get`):** `/axoloom-boot` (project-locked session bootstrap) and `/axoloom-precommit-review` (uncommitted diff impact & test checklist)

---

## Polyglot AST, ORM Lineage & Local Security

All parsers run 100% offline in pure Go (`0` external language servers, `0` external API calls):

- **22 Languages & Cross-File Resolution:** Full `go/ast` for Go plus pure-Go parsers across TypeScript / JavaScript / React / Next.js / NestJS, Python (FastAPI / Flask), Rust, Dart / Flutter, PHP (Laravel / Symfony), Java (Spring), Kotlin, Swift, C# (ASP.NET), Ruby (Rails), C / C++, Vue, Svelte, Astro, Terraform (`.tf`), raw `.sql`, and Markdown vaults, backed by a deterministic import/alias resolver (`tsconfig.json` paths, `go.mod` module paths, Python package imports, barrel `index.*` files), circular-import detector (`axoloom cycles`), and affected-test selector (`axoloom affected`).
- **ORM Schema Lineage:** Prisma (`schema.prisma`), Drizzle (`pgTable`, `mysqlTable`, `sqliteTable`), TypeORM (`@Entity`), and SQLAlchemy (`__tablename__`).
- **Strictly Local Loopback (`127.0.0.1`):** `axoloom serve` binds exclusively to `127.0.0.1:7470` on your own machine by default with strict `Host` DNS-rebinding rejection, `Sec-Fetch-Site: cross-site` CSRF blocking, `Content-Security-Policy: default-src 'self'`, `filepath.EvalSymlinks` traversal protection, anti-SSRF redirect guards on `axoloom clip`, and browser-extension write-only endpoint isolation.

---

## Ecosystem: Pair with [AxoProof](https://github.com/r17v/axoproof)

While **Axoloom** acts as the upstream **Memory & Code-Graph Brain** for your AI coding agents, [**AxoProof**](https://github.com/r17v/axoproof) (`MIT`) acts as the downstream **Independent Runtime Inspector & Owner Receipt Engine**:

- **2-Way Graph Bridge:** `AxoProof` reads `.axoloom/index.db` directly to catch undeclared sensitive HTTP endpoints and expand `--scope diff` across upstream callers, then writes SHA-256 sealed verification outcomes back into `Axoloom` handoff memory.
- **Counterfactual Live Proof:** Verifies real SQLite / PostgreSQL / Supabase persistence, unauthenticated door locks (`401/403`), negative-quantity exploits, and `375px` headless mobile DOM rendering before printing a plain-language **Owner Inspection Dossier (`EN / ID`)**.

---

## CLI Reference

```bash
axoloom init     [--dir <path>] [--vault <path>] [--repo <path>...]
axoloom index    [--dir <path>] [--vault <path>] [--repo <path>...]
axoloom serve    [--dir <path>] [--addr 127.0.0.1:7470]
axoloom mcp      [--dir <path>]
axoloom harness  [status|sync] [--dir <path>] [--global] [--json]
axoloom boot     [--dir <path>] [--project <name>] [--json] [query]
axoloom explore  [--dir <path>] [--project <name>] [--budget 1500] [--json] <query>
axoloom context  [--dir <path>] [--project <name>] [--budget 1500] [--json] <query>
axoloom blast    [--dir <path>] [--json] <symbol-or-file>
axoloom cycles   [--dir <path>] [--project <name>] [--json]
axoloom affected [--dir <path>] [--project <name>] [--json] [files...]
axoloom drift    [--dir <path>] [--project <name>] [--json]
axoloom remember [--dir <path>] [--scope global|<project>] <title> <body>
axoloom clip     [--dir <path>] [--folder Inbox] <url-or-pdf>
axoloom handoff  [--dir <path>] <device> <summary>
axoloom guard    [--json] [path]
axoloom stats    [--dir <path>] [--json]
```

---

## License

Licensed under the [Apache License, Version 2.0](./LICENSE). Third-party font and library attributions are documented in [THIRD_PARTY_NOTICES.md](./THIRD_PARTY_NOTICES.md).
