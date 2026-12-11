---
id: "pk.cli-contract"
skill: "correctness"
scope:
  - "cmd/pk/*.go"
  - "internal/cli/*.go"
  - "internal/pkerr/*.go"
level: "mandatory"
source: "docs/spec.md:255-283"
---

The global flag is `--json`. Success with `--json` prints `{"ok": true, "warnings": [], "data": {}}` on stdout. Failure with `--json` prints `{"ok": false, "warnings": [], "error": {"code", "message"}}` on stdout. Without `--json`, the result is text on stdout and errors are text on stderr. Exit `0` on success, including success with warnings. Exit `2` on usage errors. Exit `1` on every other error. A warning is also one stderr line, `warning: <message>`, with and without `--json`. `usage` means missing arguments or unknown flags. `not_found` means an unknown Repo or Ticket id. `invalid` means a field value breaks a rule in the spec. `conflict` means the Repo id or the remote is already taken. `parse` means `repos.toml` or a Ticket file cannot be read as the spec requires. `pk` with no arguments is a usage error that names the commands.
