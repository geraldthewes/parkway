---
id: "pk.home-layout"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:41-55"
---

`PARKWAY_HOME` defaults to `~/.parkway`. The process creates that directory on the first write, mode `0700`. Files it writes are mode `0600`. The store contains `parkway.lock`, `repos.toml`, `index.sqlite`, `issues/<repo>/<canonical-id>.md`, and `templates/default.md`. There is no `config.toml` in v1.
