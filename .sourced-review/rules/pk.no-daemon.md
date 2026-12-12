---
id: "pk.no-daemon"
skill: "architecture"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/prd.md:24"
---

Parkway is not an always-on background daemon. Commands run on demand and do not require a background daemon.
