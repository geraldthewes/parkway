---
id: "pk.promote"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:428-442"
---

`pk promote <id>` reads the Ticket and the Repo URL. It writes nothing and opens no connection. The payload fields are `id`, `repo`, `git_url`, `title`, `status`, `priority`, `type`, `tags`, `branch`, `external_id`, `external_url`, and `body`. Unset values are null in JSON. `tags` is an array. `git_url` is the current registry spelling. JSON `data` is `{"payload": {...}}`. When `external_id` is already set, it is in the payload so the caller updates that External ticket instead of creating another. The caller then runs `pk update --external-id --external-url`. That update still does not change status. Human stdout is the same fields as `key: value` lines, null shown as `~`, a blank line, then the body.
