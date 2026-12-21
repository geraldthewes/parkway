---
id: "pk.latency"
skill: "performance"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:286"
---

`pk list`, `pk show`, `pk update`, and `pk search` stay under 50 ms for 5,000 Tickets on a local disk, aside from a cold `pk reindex` or from `pk repo info` rewriting that Repo's Ticket files.
