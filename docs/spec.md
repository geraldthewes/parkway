# Parkway phase 1 implementation spec

| | |
| --- | --- |
| Status | Accepted implementation contract |
| Date | 2026-12-10 |
| Product language | [GLOSSARY.md](../GLOSSARY.md) |
| Product draft | [prd.md](prd.md) |

This document is the contract for building Parkway v1. Where it and the PRD disagree, this spec wins. The glossary is the language for the nouns below.

v1 is a local CLI and store for one person on one machine. A person captures a **Ticket** without leaving the checkout, and later prints a payload another tool can file as an **External ticket**. Parkway does not call that tool.

## Where this spec differs from the PRD

| Topic | This spec |
| --- | --- |
| Status | `open`, `in-progress`, `completed`, `closed` |
| **Repo** record | Id and git URL. No counter |
| **Ticket** file | `issues/<repo>/<id>.md`. The id is the **Repo**, a **Suffix**, and a **Slug**. No worktree field |
| Git URL | Stored on the **Repo** only |
| **Branch** | Empty at creation. Set later with `--branch`. Parkway does not create the git branch |
| `pk promote` | Prints a payload. Does not use the network and does not change the **Ticket** |
| `pk list` | Requires a **Repo**. `pk repo list` lists **Repos** |
| Viewers | `pk ui` and `pk web` are out of v1 |
| `config.toml` | Omitted until a setting exists |

## Runtime

- Module path: `github.com/geraldthewes/parkway`
- Binary name: `pk`
- Go 1.27 or newer. As of 2026-12-10 the latest stable release is 1.27.5. Build with the latest stable 1.27 patch at implementation time.
- `CGO_ENABLED=0`. The index uses `modernc.org/sqlite` v1.64.0 (latest stable tag as of 2026-12-10; take a newer stable tag if one exists when implementing).
- Frontmatter is YAML via `gopkg.in/yaml.v3` at its latest stable release.
- The binary makes no network connection. It may run `git` locally to compare remotes during `pk new`.

`go test ./...` and `go vet ./...` pass before the work is called done. Behavior in this document is covered by those tests, using a temporary `PARKWAY_HOME`. Tests do not touch the network or the developer's real home directory.

## Layout

`PARKWAY_HOME` defaults to `~/.parkway`. The process creates the directory on the first write, mode `0700`. Files it writes are mode `0600`.

```text
$PARKWAY_HOME/
├── parkway.lock
├── actor
├── ops.jsonl
├── repos.toml
├── index.sqlite
├── issues/
│   └── jobforge/
│       └── jobforge-k7m2qx4p-worker-retry-storm-when-queue-broker-hiccups.md
└── templates/
    └── default.md
```

There is no `config.toml` in v1.

## Repo registry

`repos.toml` is a TOML array of tables. A dotted TOML table name would nest, so the file uses this shape:

```toml
[[repos]]
id = "jobforge"
git_url = "git@github.com:org/jobforge.git"

[[repos]]
id = "JF"
git_url = "git@github.com:org/auth-service.git"
```

`git_url` is the string the user typed. A field the struct does not have, including `next_id`, is a `parse` error.

A **Repo** id:

- is case-sensitive (`JF` and `jf` are different ids)
- is one or more ASCII letters, `[A-Za-z]+`
- contains no digits, `.`, `_`, or `-`

### URL comparison

The stored spelling is the typed string. Sameness uses a comparison key:

1. Trim leading and trailing whitespace.
2. If the string has no `://` and matches `[user@]host:path`, rewrite it to `ssh://[user@]host/path`. `git@github.com:org/jobforge.git` becomes `ssh://git@github.com/org/jobforge.git`.
3. Parse the result as a URL. A string that still has no scheme or host is invalid.
4. Lowercase the scheme and the host. Leave userinfo and the path's case as typed.
5. Drop a trailing `.git` from the path, then drop trailing slashes.
6. The key is scheme, userinfo, host, port (empty when absent), and that path. Fragment and query are ignored.

These are the same **Repo**:

- `git@github.com:org/jobforge.git`
- `ssh://git@github.com/org/jobforge`
- `ssh://git@GitHub.com/org/jobforge/`

These are different **Repos**:

- `https://github.com/org/jobforge.git` (different scheme)
- `git@github.com:org/Jobforge.git` (path case)
- `git@github.com:gerald/jobforge.git` (different path)

`pk repo add <id> --git-url <url>`:

| Situation | Result |
| --- | --- |
| New id, URL key not registered | Create the **Repo** |
| New id, URL key already registered | Error `conflict`, naming the existing id. Write nothing |
| Existing id, URL key is that same **Repo** | Replace `git_url` with the typed spelling |
| Existing id, URL key belongs to another **Repo** | Error `conflict`. Write nothing |
| Existing id, URL key is a different remote | Error `conflict`. The id stays pointed at its current remote |

A duplicate `id` inside `repos.toml` is a `parse` error.

## Ticket id

A **Ticket id** is `{repo}-{suffix}-{slug}`. The first hyphen is the **Repo** boundary, because a **Repo** id contains no hyphen. `jobforge-k7m2qx4p-retry-storm` is **Repo** `jobforge`, **Suffix** `k7m2qx4p`, **Slug** `retry-storm`.

The **Suffix** is 8 characters from Crockford base32 (`0-9` and `a-z` without `i`, `l`, `o`, `u`), drawn from `crypto/rand`. If that id is already in the **Op log**, or that file already exists, mint another suffix. Eight failures is an error.

The **Slug** is taken from the title at creation: NFKD, drop combining marks, drop apostrophes, lowercase, turn other non-alphanumeric runs into one hyphen, trim hyphens, and cut to 32 characters on a hyphen when the cut lands inside a word. Readers accept a **Slug** of up to 48 characters. An empty slug is `ticket`. `pk update --title` does not change the id or the file name.

Commands require that full id. `jobforge-1` and `jobforge-0001` are invalid. There is no sequence and no alias.

The file path is `issues/<repo>/<id>.md`.

Allocation, under the lock:

1. Mint a suffix whose id is not already in the **Op log** and whose file does not exist.
2. Append the create **Op** and sync `ops.jsonl`.
3. Write the **Ticket** file.
4. Update the index.

`repos.toml` does not change. If the append fails, no **Ticket** remains. If the **Op** is durable and the file or index projection fails, the command exits `1`, the **Op** stays, and the error names the **Ticket id**.

Deleting a file by hand does not drop the **Ticket** and does not free its id. The next `pk new` mints a new suffix.

Letter-only **Repo** ids and the frozen slug are [ADR 0001](adr/0001-letter-repo-ids-and-frozen-slugs.md). The **Op log** is the **Ticket** record ([ADR 0002](adr/0002-op-log-is-the-record.md)).

## Ticket file

```markdown
---
id: jobforge-k7m2qx4p-worker-retry-storm-when-queue-broker-hiccups
repo: jobforge
title: Worker retry storm when queue broker hiccups
status: open
priority: high
type: fix
tags:
  - queue
  - retries
branch: feat/retry-storm
external_id: JF-123
external_url: https://example.invalid/browse/JF-123
created_at: 2026-12-10T17:20:00Z
updated_at: 2026-12-10T17:20:00Z
---

## Context

## Technical Details & Observations

## Tracker Promotion Draft
```

Canonical key order: `id`, `repo`, `title`, `status`, `priority`, `type`, `tags`, `branch`, `external_id`, `external_url`, `created_at`, `updated_at`.

Omit `priority`, `type`, `tags`, `branch`, `external_id`, and `external_url` when they are unset. `tags`, when present, is a YAML sequence in insertion order.

| Field | Rule |
| --- | --- |
| `id`, `repo` | Match the path. `repo` is a registered **Repo** |
| `title` | Non-empty single line |
| `status` | `open`, `in-progress`, `completed`, or `closed` |
| `priority` | Unset, or `low`, `medium`, `high`, `critical` |
| `type` | Unset, or one Conventional Commits noun, stored lowercase: `build`, `chore`, `ci`, `docs`, `feat`, `fix`, `perf`, `refactor`, `revert`, `style`, `test`. `Feat` is `feat`. Any other spelling is invalid and is not trimmed. A **Tag** or a **Branch** name does not set it |
| `tags` | Case-sensitive set. No empty tag. No newlines |
| `branch` | The work branch name, once the person or the agent has created it. No newline. Parkway does not check that the name exists in git |
| `external_id`, `external_url` | Opaque strings. No format check |
| `created_at` | The create **Op**'s time. UTC, second precision, written as RFC3339 with a `Z` suffix |
| `updated_at` | The latest **Op**'s time, same timestamp format |

Times in the **Op log** are written with a `Z` suffix. On read, `Z` and `+00:00` are the same instant. Any other offset is a `parse` error. The projected file writes the stamp stored on the **Op**. Files already written with a non-UTC offset are not migrated and must be edited by hand. `+00:00` stays valid on read. A read does not rewrite a file only to turn `+00:00` into `Z`.

The body is freeform Markdown. `templates/default.md` is body text only. `pk new` copies it into the new file. If the template is missing, Parkway writes this built-in text there and uses it:

```markdown
## Context

## Technical Details & Observations

## Tracker Promotion Draft
```

Later edits may delete or rename those headings. Parkway does not validate the body.

The **Ticket** file is a projection of the **Op log**. Readers do not parse it. `pk show`, `pk repo info`, and `pk reindex` overwrite a hand edit. A file under `issues/` that the log does not produce is a `parse` error on `pk reindex`, and that command names the path. `pk repo info` applies that same `parse` rule to the named **Repo**'s directory. `pk list`, `pk search`, `pk show`, `pk update`, and `pk promote` do not turn that file into a **Ticket**.

## Status

New **Tickets** are `open`. **Review** is something a person does while the **Ticket** is **Open**. It is not a stored value.

| Status | Meaning |
| --- | --- |
| `open` | Captured. The work branch does not exist yet |
| `in-progress` | Work has started. This is when the git branch is created, outside Parkway |
| `completed` | The change has merged. It stays `completed` |
| `closed` | The work will not be done |

Any status may be set from any other. Setting `external_id` does not change status. `completed` is allowed when `external_id` is unset. A status change leaves priority, type, tags, branch, and the external reference in place. Type can be changed at any status.

`pk list` defaults to `open` and `in-progress`.

## Writes

A **Ticket** or **Tag** write takes an exclusive advisory lock on `$PARKWAY_HOME/parkway.lock` for the append and both projections. `ops.jsonl` is appended and synced. The **Ticket** file is written to a temporary file in the same directory, synced, and renamed over the target. `pk repo add` takes that lock for the `repos.toml` temp-file replace and does not append an **Op**. `pk repo info` takes that lock for the log read and the rewrite of that **Repo**'s **Ticket** files, then releases it before printing.

Readers do not take the lock. A trailing partial line in `ops.jsonl`, one with no newline, is ignored. A reader may project a **Ticket** it read before a concurrent append. The next `pk show`, `pk repo info`, or `pk reindex` rewrites the file from the log.

An update that leaves every field unchanged appends nothing and does not rewrite the file. `updated_at` stays at the latest **Op**'s time.

## Op log

`ops.jsonl` is the **Op log**. Each line is one JSON object and ends with a newline.

Every object has `v`, `op_id`, `at`, `actor`, `repo`, and `op`. `v` is `1`. `op_id` and `actor` are ULIDs. `at` is the timestamp format above. `op` is `create`, `update`, `tag_create`, or `tag_delete`. An unknown field is a `parse` error.

A create or update **Op** also has `id`, a **Ticket id** whose **Repo** is `repo`. It has no `tag`. A `tag_create` or `tag_delete` **Op** has `tag` and no `id`. `tag` is a non-empty string with no newline. The spelling is kept as written. `repo` is a registered **Repo** id. A Tag **Op** has no `title`, `body`, `status`, or `changes`. A line that includes `id` on a Tag **Op**, or omits `tag`, is a `parse` error.

A create **Op** also has `title`, `body`, and `status`, and `changes` is absent or empty. `title` is a non-empty single line. `status` is one of the four stored statuses. An update **Op** has a non-empty `changes` array and does not include `title`, `body`, or `status`. Each change has `field` and `value` only. `field` is `title`, `status`, `priority`, `type`, `add_tag`, `remove_tag`, `branch`, `external_id`, `external_url`, or `append` (the `pk update` flag name, with a hyphen written as an underscore). The value follows that flag's rule. A type change is one of those update changes. The stored value is the lowercase noun, and an empty value clears it. A create **Op** does not carry `type`.

```json
{"v": 1, "op_id": "01ARZ3NDEKTSV4RRFFQ69G5FAV", "at": "2026-12-10T17:20:00Z", "actor": "01ARZ3NDEKTSV4RRFFQ69G5FAW", "repo": "jobforge", "id": "jobforge-k7m2qx4p-retry-storm", "op": "create", "title": "Retry storm", "body": "## Context\n", "status": "open"}
```

```json
{"v": 1, "op_id": "01ARZ3NDEKTSV4RRFFQ69G5FAX", "at": "2026-12-10T18:20:00Z", "actor": "01ARZ3NDEKTSV4RRFFQ69G5FAW", "repo": "jobforge", "id": "jobforge-k7m2qx4p-retry-storm", "op": "update", "changes": [{"field": "status", "value": "in-progress"}]}
```

```json
{"v": 1, "op_id": "01ARZ3NDEKTSV4RRFFQ69G5FAV", "at": "2026-12-17T14:00:00Z", "actor": "01ARZ3NDEKTSV4RRFFQ69G5FAW", "repo": "jobforge", "op": "tag_create", "tag": "queue"}
```

Replay applies complete lines in order. A create **Op** adds the **Ticket** and sets `created_at` and `updated_at` to `at`. A second create for that id is a `parse` error. An update **Op** applies each change in order and sets `updated_at` to `at`. An update whose id has no create is a `parse` error. A `tag_create` **Op** gives that **Repo** the **Tag**. A `tag_delete` **Op** takes it off the **Repo**. The **Repo** has the **Tag** when the latest **Op** for that exact spelling is `tag_create`. Another create or delete for the same spelling is not a `parse` error. Replay does not add a **Tag** because a **Ticket** carries the spelling, and it does not take a spelling off a **Ticket**. A Tag **Op** whose **Repo** is not registered is a `parse` error.

A trailing line with no newline is ignored. When the file has no newline, replay yields no **Tickets**. Any other bad line is a `parse` error that names `ops.jsonl` and the line number, and replay stops. An empty line, JSON that is not one object, an unknown field, and a line that breaks the rules above are that error. The line is not skipped. A rebuild that stops there does not replace the index.

## Index

`index.sqlite` is a cache. `ops.jsonl` is the record of the **Tickets** and of each **Repo**'s **Tags**. `repos.toml` remains the **Repo** registry.

```sql
CREATE TABLE tickets (
  id TEXT PRIMARY KEY,
  repo TEXT NOT NULL,
  title TEXT NOT NULL,
  status TEXT NOT NULL,
  priority TEXT,
  type TEXT,
  tags TEXT NOT NULL,
  branch TEXT,
  external_id TEXT,
  external_url TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  body TEXT NOT NULL,
  file_mtime_nsec INTEGER NOT NULL,
  file_size INTEGER NOT NULL
);

CREATE TABLE repo_tags (
  repo TEXT NOT NULL,
  tag TEXT NOT NULL,
  PRIMARY KEY (repo, tag)
);
```

When an existing `index.sqlite` lacks the `type` column, opening it adds the column with `ALTER TABLE tickets ADD COLUMN type TEXT`, and **Tickets** already in the log stay unset until an update sets one.

`tags` is a JSON array. `file_mtime_nsec` and `file_size` record the projection file at the last index rebuild, or zero when that file is missing. They are not the freshness signal. `repo_tags` is the **Repo**'s current **Tags**, one row per spelling. `pk reindex` rebuilds both tables from `ops.jsonl`. It does not add a **Tag** because a **Ticket** carries the spelling.

Before `pk show`, `pk list`, `pk search`, `pk update`, `pk promote`, `pk tag list`, `pk repo list`, or `pk repo info` answers, Parkway compares `ops.jsonl` size and mtime with the index. A mismatch replays the log into the index. A missing log is size 0 and mtime 0. Ordering uses `updated_at` descending, then **Ticket id** byte order ascending. `pk show`, `pk repo info`, and `pk reindex` also rewrite **Ticket** files. `pk list`, `pk search`, `pk update`, `pk promote`, and `pk tag list` do not rewrite files on that refresh. `pk update` still projects the **Ticket** it changes. After `pk repo info` rewrites that **Repo**'s files, the index records the new file size and mtime.

`pk list`, `pk show`, `pk update`, and `pk search` stay under 50 ms for 5,000 **Tickets** on a local disk, aside from a cold `pk reindex`, from `pk repo info` rewriting that **Repo**'s **Ticket** files, or from `pk show`, `pk list`, `pk search`, `pk update`, `pk promote`, `pk repo list`, or `pk repo info` replaying the log when `ops.jsonl` size or mtime does not match the index. Ship a benchmark. Do not fail CI on a shared runner's wall clock.

## Command contract

Global flag: `--json`.

Success on stdout when `--json` is set:

```json
{"ok": true, "warnings": [], "data": {}}
```

Failure when `--json` is set, on stdout:

```json
{"ok": false, "warnings": [], "error": {"code": "not_found", "message": "..."}}
```

Without `--json`, the result is text on stdout and errors are text on stderr.

Exit `0` on success, including success with warnings. Exit `2` on usage errors. Exit `1` on every other error.

A warning is also one stderr line, `warning: <message>`, with and without `--json`.

| Code | When |
| --- | --- |
| `usage` | Missing arguments or unknown flags |
| `not_found` | Unknown **Repo**, **Ticket id**, or **Tag** |
| `invalid` | A field value breaks a rule in this spec |
| `conflict` | The **Repo** id or the remote is already taken, or a **Tag** delete while an **Open** or **In progress** **Ticket** carries that **Tag** |
| `parse` | `repos.toml`, `ops.jsonl`, or a stray file under `issues/` cannot be read as this spec requires |

`pk` with no arguments is a usage error that names the commands below.

### `pk repo add <id> --git-url <url>`

Registers or updates a spelling, per the table above. `--git-url` is required. There is no tag flag and no external-project flag.

JSON `data`:

```json
{"repo": {"id": "jobforge", "git_url": "git@github.com:org/jobforge.git"}}
```

### `pk repo list`

Lists every **Repo**, ordered by id, byte order, case-sensitive. Each line is:

```text
jobforge	git@github.com:org/jobforge.git	open=2	in_progress=1
```

Counts come from the **Op log**. A hand edit of a **Ticket** file does not change them. Zero **Repos** prints no lines and exits `0`.

JSON `data`:

```json
{"repos": [{"id": "jobforge", "git_url": "git@github.com:org/jobforge.git", "open": 2, "in_progress": 1}]}
```

### `pk repo info <repo>`

Requires one **Repo**. With no **Repo**, an extra argument, or an unknown flag, exit `usage`. An unknown **Repo** is `not_found` and does not create `PARKWAY_HOME`.

The command takes `parkway.lock`, replays `ops.jsonl` into the index when the log is stale, and reads **Tags** and status counts from that replay. It inspects only `issues/<repo>/`. A non-canonical name, a non-file, a file the log does not produce, or `issues/<repo>` existing as a non-directory is `parse`, names the path, prints no payload, and rewrites nothing. Other **Repos** and unregistered directories under `issues/` stay with `pk reindex`.

It then rewrites every **Ticket** file in that **Repo**, all four statuses, even when the bytes already match the log. A missing file comes back. A hand edit is overwritten. A **Repo** with no **Tickets** still returns the directory path and does not create an empty directory. If one rewrite fails, exit `1`, name that **Ticket id**, print no payload, and leave files already rewritten. After a successful rewrite, the index records the new file size and mtime. The lock is released before printing.

`home` and `tickets_dir` are absolute cleaned paths. Counts come from the **Op log**. `tags` is the **Repo**'s current **Tags** in byte order.

Human stdout:

```text
id: jobforge
git_url: git@github.com:org/jobforge.git
home: /home/gerald/.parkway
tickets_dir: /home/gerald/.parkway/issues/jobforge
open: 2
in_progress: 1
completed: 4
closed: 1
tags: queue retries
```

When the **Repo** has no **Tags**, print `tags: ~`. A **Tag** may contain spaces, so that human line can be ambiguous. JSON `tags` and `pk tag list` stay exact.

JSON `data`:

```json
{"repo": {"id": "jobforge", "git_url": "git@github.com:org/jobforge.git", "home": "/home/gerald/.parkway", "tickets_dir": "/home/gerald/.parkway/issues/jobforge", "open": 2, "in_progress": 1, "completed": 4, "closed": 1, "tags": ["queue", "retries"]}}
```

JSON `data.repo` key order is `id`, `git_url`, `home`, `tickets_dir`, `open`, `in_progress`, `completed`, `closed`, `tags`. `tags` is always an array. This command is outside the 50 ms target.

### `pk new <repo> <title>`

Requires a registered **Repo**. Creates the next **Ticket** as `open`, with an empty branch, unset priority, unset type, no tags, and the template body. The title is one argument, trimmed. An empty title is `invalid`. A title that contains a newline is `invalid`.

When `git rev-parse --is-inside-work-tree` prints `true`, load every remote with `git remote get-url`. If none of those URLs share a comparison key with the **Repo**, warn and still create the **Ticket**:

```text
warning: checkout remotes do not match jobforge (git@github.com:org/jobforge.git)
```

If git fails, or the directory is not a checkout, stay quiet. The checkout path and the current branch are not written onto the **Ticket**.

JSON `data` is `{"ticket": <ticket>}` using the show object below.

### `pk list <repo>`

Requires one **Repo**. With no **Repo**, exit `usage` and name `pk repo list`. An unknown **Repo** is `not_found`.

Default statuses are `open` and `in-progress`. Repeatable `--status` replaces that default. Repeatable `--tag` keeps **Tickets** that contain every given tag (case-sensitive). Repeatable `--priority` keeps **Tickets** whose priority is one of the given values. An unset priority matches no `--priority` filter. Repeatable `--type` keeps **Tickets** whose **Type** is one of the given nouns, compared case-insensitively. An unset **Type** matches no `--type` filter. `--type=` is `invalid`. With no `--type`, every **Type** is included. `--type` combines with `--status`, `--tag`, and `--priority` the way those flags already combine. A **Tag** of the same spelling does not match `--type`.

Order by `updated_at` descending, then by **Ticket id** byte order ascending.

Human lines pad **Ticket id**, status, priority, and **Type** to the longest value in that result, with two spaces between columns. Title is last and unpadded. Priority and **Type** are `-` when unset. There is no header. An empty result prints nothing. A TTY and a pipe print the same bytes:

```text
jobforge-k7m2qx4p-worker-retry-storm-when-queue-broker-hiccups  open  high  fix  Worker retry storm when queue broker hiccups
```

JSON `data`:

```json
{"tickets": [{"id": "jobforge-k7m2qx4p-worker-retry-storm-when-queue-broker-hiccups", "repo": "jobforge", "title": "...", "status": "open", "priority": "high", "type": "fix", "tags": ["queue"], "branch": null, "external_id": null, "updated_at": "2026-12-10T17:20:00Z"}]}
```

List objects omit the body.

### `pk show <id>`

Human output is the projected file bytes. `pk show` rewrites that file from the log before returning it. An unknown id is `not_found`.

JSON `data.ticket`:

```json
{
  "id": "jobforge-k7m2qx4p-worker-retry-storm-when-queue-broker-hiccups",
  "repo": "jobforge",
  "title": "Worker retry storm when queue broker hiccups",
  "status": "open",
  "priority": "high",
  "type": "fix",
  "tags": ["queue", "retries"],
  "branch": null,
  "external_id": null,
  "external_url": null,
  "created_at": "2026-12-10T17:20:00Z",
  "updated_at": "2026-12-10T17:20:00Z",
  "body": "## Context\n",
  "path": "issues/jobforge/jobforge-k7m2qx4p-worker-retry-storm-when-queue-broker-hiccups.md"
}
```

`path` is relative to `PARKWAY_HOME`. Unset optional fields are JSON `null`. `tags` is always an array.

### `pk update <id>`

Flags, all optional, at least one required:

| Flag | Effect |
| --- | --- |
| `--title` | Replace the title. Empty or multi-line is `invalid` |
| `--status` | One of the four statuses |
| `--priority` | One of the four priorities. `--priority=` clears it |
| `--type` | One of the eleven **Type** nouns. `Feat` is stored as `feat`. `--type=` clears it. Repeated flags apply left to right |
| `--add-tag` | Append the tag on the **Ticket** if it is absent. Repeatable. A spelling the **Repo** does not have is confirmed before any append, per below |
| `--remove-tag` | Remove every equal tag from that **Ticket**. Repeatable. A missing tag is success. This does not append `tag_delete` |
| `--branch` | Store the name. `--branch=` clears it |
| `--external-id` | Store the **External ticket** id. `--external-id=` clears it |
| `--external-url` | Store the url. `--external-url=` clears it |
| `--append` | Add a Markdown chunk at the end of the body |

Flags apply left to right. An omitted flag leaves the field alone. A present flag whose value is empty clears `priority`, `type`, `branch`, `external_id`, or `external_url`. `--append` with an empty string is `invalid`. A tag that is empty or contains a newline is `invalid`.

`--append` joins with a blank line when the body is non-empty: trim trailing whitespace on the existing body, write `\n\n`, then the chunk. The chunk is stored as given. The body text is kept when the flag is omitted. The file is re-projected from the log.

`pk update` applies to the log and ignores a hand-edited file. One **Op** records the flags in order when the **Ticket** changed. The file projection is one atomic replace. JSON `data` is the show object. `updated_at` moves only when that **Ticket** **Op** is appended.

`--add-tag` of a spelling the **Repo** does not have asks on stderr, when stdin is a terminal and the command did not pass `--json`:

```text
Do you want to create new tag queues yes/no
```

The tag in that line is the spelling. The answer is one line from stdin. `yes` and `no` match in either case after trimming space. One question is asked per distinct new spelling, in flag order, and all of them are asked before any append. `no`, any other answer, or EOF is `invalid` and appends nothing. The other flags in that command do not apply. Without a terminal, or with `--json`, the command is `invalid`, prints `tag "<tag>" is not on repo "<repo>"`, and appends nothing. `pk tag create` is how a non-interactive caller creates the **Tag**. An empty tag, or a tag that contains a newline, is `invalid` and does not ask.

`yes` appends one `tag_create` per distinct new spelling that the **Repo** still lacks, then one **Ticket** update if the **Ticket** changed. A `tag_create` that is already durable stays if the **Ticket** append fails. If the **Ticket** already carries the spelling, `yes` still appends `tag_create` and appends no **Ticket** **Op**.

### `pk tag create <repo> <tag>`

Appends `tag_create` and prints the tag name. It does not ask. If the **Repo** already has that **Tag**, it prints the name and appends nothing. An unknown **Repo** is `not_found`. An empty tag or a tag that contains a newline is `invalid`. A **Repo** id that is not letters is `invalid`.

JSON `data`: `{"tag": "queues"}`.

### `pk tag list <repo>`

Prints each current **Tag** name, one per line, in byte order. Names only. A **Tag** no **Ticket** carries is included. A spelling a **Ticket** still carries after `tag_delete` is not. An empty list prints nothing and exits `0`. An unknown **Repo** is `not_found`.

JSON `data`: `{"tags": ["queue"]}`, or `{"tags": []}` when the **Repo** has none.

### `pk tag delete <repo> <tag>`

Appends `tag_delete` and prints the tag name. **Completed** and **Closed** **Tickets** keep the spelling. An **Open** or **In progress** **Ticket** in that **Repo** that carries it is `conflict` and appends nothing. A **Tag** the **Repo** does not have is `not_found` and appends nothing, including when an **Open** **Ticket** still carries the spelling. Another **Repo**'s **Tag** with the same spelling does not block the delete.

JSON `data`: `{"tag": "queues"}`.

### `pk search <query>`

The query is required. It is split on Unicode whitespace. An empty query, or a query of only whitespace, is `invalid`.

Each token must occur as a case-insensitive substring in the title, the body, a tag, or the Ticket id. Every token must match. Priority, type, branch, and the external reference are not search fields. Repeatable `--type` filters **Type** the same way as `pk list`, and `--type=` is `invalid`. The query text is still required.

Default scope is every **Repo** and every status. `--repo` limits to one registered **Repo**. Repeatable `--status` limits status the same way as `pk list`.

Order and output match `pk list`. JSON `data` is `{"tickets": [...]}` with the list object shape.

### `pk promote <id>`

Reads the **Ticket** from the log and the **Repo** URL. Writes nothing. Opens no connection. A hand-edited file is left unchanged and is not the payload.

The payload fields are `id`, `repo`, `git_url`, `title`, `status`, `priority`, `type`, `tags`, `branch`, `external_id`, `external_url`, and `body`. Unset values are null in JSON. `tags` is an array. `git_url` is the current registry spelling.

JSON `data`:

```json
{"payload": {"id": "jobforge-k7m2qx4p-worker-retry-storm-when-queue-broker-hiccups", "repo": "jobforge", "git_url": "git@github.com:org/jobforge.git", "title": "...", "status": "in-progress", "priority": null, "type": null, "tags": [], "branch": "feat/retry-storm", "external_id": null, "external_url": null, "body": "..."}}
```

When `external_id` is already set, it is in the payload so the caller updates that **External ticket** instead of creating another. The caller then runs `pk update --external-id --external-url`. That update still does not change status.

Human stdout is the same fields as `key: value` lines, null shown as `~`, a blank line, then the body.

### `pk reindex`

Replays `ops.jsonl`, rebuilds `index.sqlite` (both `tickets` and `repo_tags`), and rewrites each **Ticket** file. It does not change `repos.toml` and does not warn. It does not invent a **Tag** from a **Ticket** spelling. A directory under `issues/` that is not a registered **Repo** is a `parse` error. A file whose name is not a **Ticket id**, or a file the log does not produce, is a `parse` error. The command names the path. A failed rebuild does not replace the index and does not turn a stray file into an **Op**. A logged **Ticket** whose file was deleted is rewritten.

JSON `data`: `{"tickets": <n>, "repos": <n>}`.

## Out of v1

The binary has no `ui` or `web` command. It does not create git branches, record worktrees, delete **Tickets**, remove or rename **Repos**, call MCP, or read a config file. The **Slug** is part of the **Ticket id** and the file name.

## Deliverables beyond the binary

The implementation adds a root `README.md` that states what Parkway is, how to build `pk`, what `PARKWAY_HOME` is, and the command list, and points here and at `GLOSSARY.md`.

## Acceptance tests

Each row is a test.

| # | Behavior |
| --- | --- |
| 1 | `pk repo add jobforge --git-url git@github.com:org/jobforge.git` creates `repos.toml` with `id` and `git_url` and no `next_id` |
| 2 | Adding `JF` with `https://github.com/org/jobforge.git` succeeds. Adding `other` with `ssh://git@GitHub.com/org/jobforge` after the SSH form is registered fails and names `jobforge` |
| 3 | `pk repo add jobforge --git-url git@github.com:gerald/jobforge.git` fails and leaves the original URL in place |
| 4 | Re-adding `jobforge` with a new spelling of the same remote updates `git_url` only |
| 5 | Id `JF` and id `jf` can both exist when their remotes differ. Id `-x` and id `x-` are rejected |
| 6 | `pk new jobforge "Retry storm"` writes `issues/jobforge/jobforge-<suffix>-retry-storm.md`, status `open`, template body, no branch, no priority, no type, no tags, and UTC timestamps ending in `Z` |
| 7 | A second `pk new` writes a different id. After deleting that file by hand, the next `pk new` does not reuse it |
| 8 | Two concurrent `pk new` processes receive different ids. `repos.toml` is unchanged |
| 9 | `pk new` inside a checkout whose remotes do not match warns on stderr and still creates the file. Outside a checkout it does not warn |
| 10 | `pk new` does not write a worktree path, a branch, or a git URL into the **Ticket** |
| 11 | `pk list` with no **Repo** exits `2` and mentions `pk repo list`. `pk list missing` exits `1` |
| 12 | `pk list jobforge` shows `open` and `in-progress` only, `updated_at` descending, then id ascending. `--status completed` shows completed **Tickets** |
| 13 | `--tag a --tag b` requires both tags. `--priority high` skips **Tickets** with no priority. `--type fix` keeps **Tickets** whose **Type** is `fix` and skips a **Tag** spelled `fix` |
| 14 | `pk repo list` reports id, URL, and open / in-progress counts |
| 15 | `pk update --status in-progress --branch feat/retry` sets those fields and leaves tags alone. `--branch=` removes the branch. Moving back to `open` keeps the branch |
| 16 | `--append` adds the chunk under a blank line and preserves earlier body text |
| 17 | A direct edit of a **Ticket** file is overwritten by `pk show`, `pk repo info`, and `pk reindex`. `pk show`, `pk search`, `pk list`, and `pk promote` return the log |
| 18 | `pk search "retry storm"` matches across **Repos** and across `completed` and `closed`. `--repo` and `--status` narrow it. Search is case-insensitive. `--tag` filters stay case-sensitive |
| 19 | `pk promote` exits `0`, prints `git_url` from the registry and the full body, and leaves the file's bytes unchanged |
| 20 | After `pk update --external-id JF-123 --external-url https://example.invalid/JF-123`, status is unchanged and a second `pk promote` includes that id |
| 21 | Commands require the full id. `jobforge-1` and `jobforge-0001` are invalid. `pk update --title` does not change the id or the file name |
| 22 | A **Repo** id is letters only. `job-forge` is rejected. `JF` and `jf` remain distinct |
| 23 | `pk reindex` replays the **Op log** and rewrites **Ticket** files. It does not change `repos.toml` and does not warn. A file the log does not produce, or whose name is not a **Ticket id**, is a `parse` error and does not replace the index |
| 24 | A file under `issues/` that the log does not produce is a `parse` error on `pk reindex` and names the path |
| 25 | `--json` success and failure use the envelopes in this spec. A remote mismatch is exit `0` with a warning on stderr and in `warnings` |
| 26 | `pk tag create jobforge queues` prints `queues` and appends one `tag_create`. A second create prints `queues` and appends nothing. `pk tag list jobforge` prints each **Tag** name in byte order. An empty list prints nothing and exits `0` |
| 27 | `pk tag delete` of a **Tag** an **Open** or **In progress** **Ticket** carries is `conflict` and appends nothing. After that **Ticket** is **Completed**, delete prints the name, appends `tag_delete`, and `pk tag list` omits it. `pk list --status completed --tag` still finds the **Ticket**. Moving it back to **Open** leaves the spelling, and a second delete is `not_found` |
| 28 | `pk update --add-tag` of a new **Tag** without a terminal is `invalid` and does not change the **Ticket**. On a terminal, `no` appends nothing. `yes` appends `tag_create` and, when the **Ticket** changed, one update. `--json` on a terminal does not ask. Two new spellings ask twice, then append two `tag_create` **Ops** and one update. `--remove-tag` does not append `tag_delete` |
| 29 | `pk reindex` rebuilds **Tags** from Tag **Ops**. A **Ticket** spelling with no Tag **Op** is not a **Tag**. A Tag **Op** for an unregistered **Repo**, or a Tag **Op** that includes `id`, is `parse` and does not replace the index |
| 30 | `pk update --type Feat` appends an update **Op** with field `type` and value `feat`. `--type=` clears it and appends that clear. Repeating the stored noun appends nothing. `feature`, and `--type=` on `pk list` or `pk search`, are `invalid` and write nothing. A search token does not match **Type**. The human list column after priority is the noun, or `-` when unset. Show JSON, list JSON, and `pk promote` include `type`, null when unset |
| 31 | `pk repo info jobforge` rewrites that **Repo**'s **Ticket** files, prints absolute `home` and `tickets_dir`, status counts, and current **Tags**. An empty **Repo** does not create `issues/jobforge`. A missing **Repo** is `not_found` and does not create `PARKWAY_HOME`. A stray file under `issues/jobforge/` is `parse` and rewrites nothing. JSON `data.repo` uses the key order in this spec |
