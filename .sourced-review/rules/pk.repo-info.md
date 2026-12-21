---
id: "pk.repo-info"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:346-378"
---

`pk repo info <repo>` requires one Repo. With no Repo, an extra argument, or an unknown flag, exit `usage`. An unknown Repo is `not_found` and does not create `PARKWAY_HOME`. The command takes `parkway.lock`, replays `ops.jsonl` into the index when the log is stale, and reads Tags and status counts from that replay. It inspects only `issues/<repo>/`. A non-canonical name, a non-file, a file the log does not produce, or `issues/<repo>` existing as a non-directory is `parse`, names the path, prints no payload, and rewrites nothing. Other Repos and unregistered directories under `issues/` stay with `pk reindex`. It then rewrites every Ticket file in that Repo, all four statuses, even when the bytes already match the log. A missing file comes back. A hand edit is overwritten. A Repo with no Tickets still returns the directory path and does not create an empty directory. If one rewrite fails, exit `1`, name that Ticket id, print no payload, and leave files already rewritten. After a successful rewrite, the index records the new file size and mtime. The lock is released before printing. `home` and `tickets_dir` are absolute cleaned paths. Human stdout is `key: value` lines for `id`, `git_url`, `home`, `tickets_dir`, `open`, `in_progress`, `completed`, `closed`, and `tags`. Tags are space-separated in byte order, or `tags: ~` when the Repo has none. JSON `data.repo` uses that same key order. `tags` is always an array. This command is outside the 50 ms target.
