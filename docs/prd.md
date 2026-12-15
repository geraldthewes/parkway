# Product Requirements Document (PRD): *Parkway* (pk)

| *Metadata* | *Value* |
| --- | --- |
| *Document Status* | Draft v2.1 — Consolidated Specification |
| *Last Updated* | December 10, 2026 |
| *Primary Persona* | Solo Software Engineer operating across 100+ Git worktrees & AI coding agents |
| *External System of Record* | Generic Team Ticket System (e.g., Jira, Linear, Monday.com — promoted selectively via MCP) |

## 1. Problem Statement & Core Thesis

### 1.1 The Problem

When executing complex engineering tasks across dozens or hundreds of Git worktrees, developers constantly encounter side issues, edge cases, refactors, and bugs. Stopping to create a ticket in a heavy or slow external tracker interrupts deep work. Conversely, storing scratch tickets inside a repository breaks down across 100+ worktrees: state scatters across working trees, private diagnostic notes risk leaking into shared repos, and maintaining a single source of truth becomes cumbersome.

### 1.2 Core Thesis

A *personal, out-of-repo local issue parking lot*—structured around human-readable Markdown files, designed for AI coding agents via CLI and JSON, and paired with a modern terminal UI and on-demand local HTML viewer—gives developers fast capture now and deliberate promotion to a team ticket system (such as Jira or Linear) via MCP when ready to work on an issue.

### 1.3 Non-Goals

- *Not a team or shared issue tracker:* Parkway is personal scratch-and-triage storage, not a multi-user collaboration system.
- *Not a replacement for the team tracker:* External trackers (Jira, Linear, etc.) remain the shared organizational system once a ticket is promoted.
- *Not an always-on background daemon:* Local web viewing and agent integrations run on demand or per command without requiring background daemons.

## 2. Repository Identifiers & Ticket ID Rules

### 2.1 User-Defined Repo Identifiers

- Each registered repository is assigned a short local identifier (such as `jobforge` or `JF`) and mapped to its canonical Git remote URL (`git_url`).
- Parkway *does not enforce* casing, character set beyond safe identifier/path usage, or length on the repo identifier—whether the user prefers lowercase (`jobforge`), uppercase (`JF`), or another clear identifier is entirely up to the user.

### 2.2 Ticket ID Format

- Every ticket ID is `{repo}-{suffix}-{slug}`:
  - `jobforge` → `jobforge-k7m2qx4p-worker-retry-storm-when-queue-broker-hiccups`
  - `JF` → `JF-h3j5k7m9-auth-token-race`
- The suffix is 8 lowercase Crockford base32 characters (`0-9` and `a-z` without `i`, `l`, `o`, `u`). The slug is taken from the title at creation and does not change when the title changes.
- The ticket ID is the canonical id in YAML frontmatter and the file name `issues/<repo>/<id>.md`. `jobforge-0001` is not an id. There is no sequence and no alias.

## 3. Architecture & Storage Model

### 3.1 External Storage Layout

All Parkway state lives *outside all Git repositories and worktrees* by default (configurable via `PARKWAY_HOME`, defaulting to `~/.parkway`):

```text
~/.parkway/
├── config.toml                 # Global settings, MCP promotion defaults, UI preferences
├── repos.toml                  # Short repo ID -> git_url and optional tracker defaults
├── index.sqlite                # Rebuildable search/query cache derived from Markdown files
├── issues/
│   ├── jobforge/
│   │   ├── jobforge-k7m2qx4p-worker-retry-storm-when-queue-broker-hiccups.md
│   │   └── jobforge-m4n8p2qr-stale-lock-cleanup.md
│   └── JF/
│       └── JF-h3j5k7m9-auth-token-race.md
└── templates/
    └── default.md
```

- *Markdown as Source of Truth:* Each ticket is a Markdown file with YAML frontmatter under `~/.parkway/issues/<repo>/`, keeping rich notes, logs, and snippets inspectable in any editor or CLI tool.
- *SQLite as Rebuildable Cache:* `index.sqlite` speeds up filtering, full-text search, and TUI/Web rendering; `pk reindex` can rebuild it cleanly from the Markdown files at any time.
- *Worktree Independence:* State stays centralized outside every worktree while still recording worktree, branch, and git_url metadata on each ticket.

### 3.2 Repo Registry (`~/.parkway/repos.toml`)

```toml
[repos.jobforge]
git_url = "git@github.com:org/jobforge.git"
default_tags = ["backend"]
external_project = "JF-CORE"

[repos.JF]
git_url = "git@github.com:org/auth-service.git"
default_tags = ["auth"]
```

### 3.3 Ticket Schema (`~/.parkway/issues/<repo>/<id>.md`)

```markdown
---
id: jobforge-k7m2qx4p-worker-retry-storm-when-queue-broker-hiccups
repo: jobforge
git_url: git@github.com:org/jobforge.git
title: Worker retry storm when queue broker hiccups
status: parked # parked | ready | promoted | archived
priority: high # low | medium | high | critical
tags: [queue, retries, resilience]
worktree: /Users/dev/worktrees/jobforge-wt-42
branch: feat/job-scheduler
external_id: null
external_url: null
created_at: 2026-12-10T12:20:00-05:00
updated_at: 2026-12-10T12:20:00-05:00
---

## Context
Discovered while testing broker reconnect behavior in `jobforge-wt-42`.

## Technical Details & Observations
- Stack traces, reproduction steps, payloads, file paths, and agent diagnostics.
- Unbounded length; supports fenced code blocks, tables, and notes that should stay out of the shared tracker or git.

## Tracker Promotion Draft
- **Summary:** Add jittered backoff and circuit breaker on broker reconnects.
- **Acceptance Criteria:** ...
```

## 4. Functional Requirements

### 4.1 CLI & Agent Interface

- *Deterministic commands & `--json` output:* Support `--json` across commands so coding agents and scripts can query, create, inspect, update, and prepare promotions reliably.
- *Core commands:*
  - `pk repo add <repo> --git-url <url>` — Register or update a short repo identifier and its Git remote URL.
  - `pk new <repo> "<title>"` — Create a `{repo}-{suffix}-{slug}` Markdown ticket in `~/.parkway/issues/<repo>/`, capturing repo, git_url, current worktree and branch (when applicable), and timestamps.
  - `pk list <repo>` — List tickets for `<repo>` with filters for `--status`, `--tag`, `--priority`, and `--json`.
  - `pk show <id>` — Display full frontmatter and Markdown body for a ticket ID such as `jobforge-k7m2qx4p-worker-retry-storm-when-queue-broker-hiccups` or `JF-h3j5k7m9-auth-token-race` (supports `--json`).
  - `pk update <id>` — Update fields such as `--status`, `--priority`, `--add-tag` / `--remove-tag`, `--external-id`, or `--external-url`, refreshing `updated_at`.
  - `pk search "<query>"` — Full-text search across tickets, optionally scoped with `--repo <repo>`.
  - `pk promote <id>` — Prepare or execute promotion of the ticket to the team tracker via MCP and record `external_id` (and `external_url` if available).
  - `pk reindex` — Rebuild `index.sqlite` from the Markdown files on disk.
- *Worktree mismatch check:* If `pk new <repo>` runs inside a Git directory whose origin remote URL does not match `repos.<repo>.git_url`, emit a clear warning on stderr / JSON output without blocking ticket creation.

### 4.2 Terminal UI (`pk ui`)

- Modern keyboard-first TUI (and optional mouse support) designed for fast triage across repos and worktrees.
- Supports filtering by repo identifier, status, tag, and search query, with a split-pane view showing ticket metadata, git_url, and rendered Markdown notes.

### 4.3 On-Demand Local HTML Server (`pk web`)

- Launches a lightweight local HTTP server bound strictly to `127.0.0.1` on demand and opens the browser automatically (unless `--no-open`).
- Features clean 2026-grade typography, light/dark mode synced to OS preference, syntax-highlighted code blocks, collapsible technical sections, repo/status/tag filtering, and quick copy for MCP promotion payloads.
- Stops cleanly on `Ctrl+C` (with optional idle auto-shutdown).

### 4.4 Team Tracker Promotion via MCP

- *Intentional promotion:* Tickets stay in Parkway until explicitly promoted via `pk promote <id>`.
- *Rich-to-clean handoff:* Combines ticket metadata (id, repo, git_url), the Tracker Promotion Draft section, and relevant technical context into a structured payload for creating a ticket in whatever external system (Jira, Linear, etc.) your MCP server targets.
- *Back-reference tracking:* Stores the resulting `external_id` (and `external_url` / timestamp when available) in the local ticket's frontmatter so local notes remain linked to the shared issue.

## 5. Non-Functional Requirements & Guardrails

- *Performance:* Standard CLI commands (`new`, `list`, `show`, `update`, `search`) should complete in *less than 50 ms* for up to 5,000 tickets.
- *Data Integrity:* Use atomic writes (write temporary file + rename) when creating or updating `.md` files and `repos.toml`.
- *Local Privacy:* Keep all notes and diagnostic dumps on local disk; bind `pk web` strictly to `127.0.0.1` and make outbound calls only when explicitly promoting to an external tracker.

## 6. Phased Roadmap

1. *Phase 1 — Core CLI & External Store:* `~/.parkway` directory setup, `repos.toml` registry, `{repo}-{suffix}-{slug}` ticket ids, YAML frontmatter handling, SQLite indexer, and `--json` support.
2. *Phase 2 — MCP Promotion:* `pk promote <id>` workflow, generic structured MCP payload output, and `external_id` / `external_url` frontmatter persistence.
3. *Phase 3 — TUI & Local Web Viewer:* Keyboard-driven `pk ui` and local `127.0.0.1` HTML viewer (`pk web`).

## 7. Open Questions to Finalize Implementation

1. *Language & runtime:* Single static binary (Go or Rust—fast startup, rich TUI crates/packages, embedded HTML assets) or TypeScript/Python?
2. *MCP invocation mode:* Does Parkway emit a structured promotion payload/command for your coding agent's MCP client, or call an MCP server/endpoint directly from the CLI?
3. *Post-promotion status:* Should `pk promote <id>` set `status: promoted` while keeping the ticket in `~/.parkway/issues/<repo>/` as a local reference, or move it to an archive state?
