---
id: "pk.repo-registry"
skill: "correctness"
scope:
  - "internal/registry/*.go"
  - "internal/cli/*.go"
level: "mandatory"
source: "docs/spec.md:59-73"
---

`repos.toml` is a TOML array of tables (`[[repos]]`), because an id may contain `.`. Each Repo has `id`, `git_url`, and `next_id`. `git_url` is the string the user typed. `next_id` is the next sequence integer to allocate. A new Repo starts at `1`. The counter never decreases.
