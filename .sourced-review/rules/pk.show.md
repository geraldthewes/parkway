---
id: "pk.show"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:382-407"
---

Human `pk show <id>` output is the file bytes. An unknown id is `not_found`. JSON `data.ticket` carries `id`, `repo`, `title`, `status`, `priority`, `type`, `tags`, `branch`, `external_id`, `external_url`, `created_at`, `updated_at`, `body`, and `path`. `path` is relative to `PARKWAY_HOME`. Unset optional fields are JSON `null`. `tags` is always an array.
