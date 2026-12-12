---
id: "pk.list"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:325-345"
---

`pk list <repo>` requires one Repo. With no Repo, exit `usage` and name `pk repo list`. An unknown Repo is `not_found`. Default statuses are `open` and `in-progress`. Repeatable `--status` replaces that default. Repeatable `--tag` keeps Tickets that contain every given tag, case-sensitive. Repeatable `--priority` keeps Tickets whose priority is one of the given values. An unset priority matches no `--priority` filter. Order by recency descending, then by sequence ascending. The human line is tab-separated `<id><tab><status><tab><priority or -><tab><title>`. JSON `data` is `{"tickets": [...]}` with `id`, `repo`, `title`, `status`, `priority`, `tags`, `branch`, `external_id`, and `updated_at`. List objects omit the body.
