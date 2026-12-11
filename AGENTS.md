# Axoloom - Repository Engineering & OSS Hygiene Rules

> Single-Master Rules (`CLAUDE.md` is symlinked to this file). This is a **100% generic Open-Source repository**.

## 1. Strict Public OSS Privacy Firewall (Non-Negotiable)
- **Zero Private Data:** Never commit proprietary client names, brand names, internal workspace/project identifiers, local OS usernames, private domains, or server IP addresses in source code, tests, comments, fixtures, docs, or Git commit messages.
- **Mandatory Pre-Commit Privacy Scan:** Run `axoloom guard` on changed paths (or repo root) and verify `0 findings` before every commit or push.

## 2. Architecture & Build Invariants
- **Pure-Go SQLite Portability (`CGO_ENABLED=0`):** Keep SQLite dependencies pure Go so cross-OS builds (macOS arm64, Linux x86_64/arm64) succeed without CGo.
- **No Desktop Shell or Telemetry Bloat:** Do not introduce Electron, remote telemetry beacons, or proprietary multi-tenant SaaS billing modules without an explicit design approval.
- **Surgical Edits & Workspace Hygiene:** Run `git status --short` first and preserve pre-existing uncommitted work (`internal/mcp/server.go`, `internal/store/store.go`, etc.) unless the user explicitly asks to include or revert them.

## 3. Verification Gates
```bash
CGO_ENABLED=0 go vet ./... && CGO_ENABLED=0 go test ./... && CGO_ENABLED=0 go build -o /dev/null ./...
axoloom guard .
```
