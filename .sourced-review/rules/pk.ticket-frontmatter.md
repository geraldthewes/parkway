---
id: "pk.ticket-frontmatter"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:141-199"
---

Canonical key order is `id`, `repo`, `title`, `status`, `priority`, `type`, `tags`, `branch`, `external_id`, `external_url`, `created_at`, `updated_at`. Omit `priority`, `type`, `tags`, `branch`, `external_id`, and `external_url` when they are unset. `tags`, when present, is a YAML sequence in insertion order. `id` and `repo` match the path, and `repo` is a registered Repo. `title` is a non-empty single line. `status` is `open`, `in-progress`, `completed`, or `closed`. `priority` is unset, or `low`, `medium`, `high`, or `critical`. `type` is unset, or one of `build`, `chore`, `ci`, `docs`, `feat`, `fix`, `perf`, `refactor`, `revert`, `style`, or `test`, stored lowercase. `tags` is a case-sensitive set with no empty tag and no newlines. `branch` is the work branch name once the person or the agent has created it, with no newline; Parkway does not check that the name exists in git. `external_id` and `external_url` are opaque strings with no format check. `created_at` is set once, RFC3339 local time with a numeric offset, second precision. `updated_at` uses that same format and is set on each CLI write that changes the file.
