---
id: "pk.repo-id"
skill: "correctness"
scope:
  - "internal/registry/*.go"
  - "internal/cli/*.go"
level: "mandatory"
source: "docs/spec.md:75-81"
---

A Repo id is case-sensitive (`JF` and `jf` are different ids), non-empty, uses only ASCII letters, digits, `.`, `_`, and `-`, starts with a letter or digit, and does not end with `-`.
