---
id: "pk.repo-add-outcomes"
skill: "correctness"
scope:
  - "internal/registry/*.go"
  - "internal/cli/*.go"
level: "mandatory"
source: "docs/spec.md:106-116"
---

`pk repo add <id> --git-url <url>`: a new id whose URL key is not registered creates the Repo with `next_id = 1`; a new id whose URL key is already registered returns `conflict`, names the existing id, and writes nothing; an existing id whose URL key is that same Repo replaces `git_url` with the typed spelling; an existing id whose URL key belongs to another Repo returns `conflict` and writes nothing; an existing id whose URL key is a different remote returns `conflict` and the id stays pointed at its current remote. A duplicate `id` inside `repos.toml` is a `parse` error.
