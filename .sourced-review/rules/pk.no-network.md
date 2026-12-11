---
id: "pk.no-network"
skill: "security"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:35"
---

The binary makes no network connection. It may run `git` locally to compare remotes during `pk new`.
