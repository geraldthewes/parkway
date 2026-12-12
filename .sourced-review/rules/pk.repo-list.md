---
id: "pk.repo-list"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:295-309"
---

`pk repo list` lists every Repo, ordered by id, byte order, case-sensitive. Each human line is `<id><tab><git_url><tab>open=<n><tab>in_progress=<n>`. Counts include direct file edits, because the command refreshes the index first. Zero Repos prints no lines and exits `0`. JSON `data` is `{"repos": [{"id", "git_url", "open", "in_progress"}]}`.
