---
id: "pk.search"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:418-426"
---

`pk search <query>` requires a query, split on Unicode whitespace. An empty query, or a query of only whitespace, is `invalid`. Each token must occur as a case-insensitive substring in the title, the body, a tag, or the canonical id. Every token must match. Priority, type, branch, and the external reference are not search fields. Repeatable `--type` filters Type the same way as `pk list`, and `--type=` is invalid. The query text is still required. Default scope is every Repo and every status. `--repo` limits to one registered Repo. Repeatable `--status` limits status the same way as `pk list`. Order and output match `pk list`. JSON `data` is `{"tickets": [...]}` with the list object shape.
