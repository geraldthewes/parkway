---
id: "pk.list"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:394-414"
---

`pk list <repo>` requires one Repo. With no Repo, exit `usage` and name `pk repo list`. An unknown Repo is `not_found`. Default statuses are `open` and `in-progress`. Repeatable `--status` replaces that default. Repeatable `--tag` keeps Tickets that contain every given tag, case-sensitive. Repeatable `--priority` keeps Tickets whose priority is one of the given values. An unset priority matches no `--priority` filter. Repeatable `--type` keeps Tickets whose Type is one of the given nouns, case-insensitively. An unset Type matches no `--type` filter. `--type=` is invalid. A Tag of the same spelling does not match `--type`. Order by updated_at descending, then by Ticket id byte order ascending. Human lines pad Ticket id, status, priority, and Type to the longest value in that result, with two spaces between columns. Title is last and unpadded. Priority and Type are `-` when unset. There is no header. An empty result prints nothing. A TTY and a pipe print the same bytes. JSON `data` is `{"tickets": [...]}` with `id`, `repo`, `title`, `status`, `priority`, `type`, `tags`, `branch`, `external_id`, and `updated_at`. List objects omit the body.
