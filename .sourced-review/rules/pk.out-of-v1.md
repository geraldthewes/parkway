---
id: "pk.out-of-v1"
skill: "architecture"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:429-431"
---

The binary has no `ui` or `web` command. It does not create git branches, record worktrees, delete Tickets, remove or rename Repos, call MCP, or read a config file. Filename slugs are not part of the path.
