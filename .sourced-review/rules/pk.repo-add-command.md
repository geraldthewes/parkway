---
id: "pk.repo-add-command"
skill: "correctness"
scope:
  - "internal/registry/*.go"
  - "internal/cli/*.go"
level: "mandatory"
source: "docs/spec.md:285-293"
---

`pk repo add <id> --git-url <url>` registers or updates a spelling per that table. `--git-url` is required. There is no tag flag and no external-project flag. JSON `data` is `{"repo": {"id", "git_url", "next_id"}}`.
