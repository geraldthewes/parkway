---
id: "pk.ticket-parse"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:196"
---

A file whose frontmatter cannot be parsed, or whose `id` or `repo` disagrees with its path, is a `parse` error on any command that reads it. The command names the path and does not skip the file.
