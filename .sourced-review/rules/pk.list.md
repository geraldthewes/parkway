---
id: "pk.list"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:360-380"
---

`pk list <repo>` requires one Repo. With no Repo, exit `usage` and name `pk repo list`. An unknown Repo is `not_found`. Default statuses are `open` and `in-progress`. Repeatable `--status` replaces that default. Repeatable `--tag` keeps Tickets that contain every given tag, case-sensitive. Repeatable `--priority` keeps Tickets whose priority is one of the given values. An unset priority matches no `--priority` filter. Repeatable `--type` keeps Tickets whose Type is one of the given nouns, case-insensitively. An unset Type matches no `--type` filter. `--type=` is invalid. A Tag of the same spelling does not match `--type`. Order by recency descending, then by sequence ascending. The human line is tab-separated `<id><tab><status><tab><priority or -><tab><type or -><tab><title>`. JSON `data` is `{"tickets": [...]}` with `id`, `repo`, `title`, `status`, `priority`, `type`, `tags`, `branch`, `external_id`, and `updated_at`. List objects omit the body.
