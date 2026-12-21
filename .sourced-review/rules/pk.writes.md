---
id: "pk.writes"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:216-222"
---

Commands that write take an exclusive advisory lock on `$PARKWAY_HOME/parkway.lock` for the whole mutation. Markdown and `repos.toml` are written to a temporary file in the same directory, synced, and renamed over the target. `pk repo info` takes that lock for the log read and the rewrite of that Repo's Ticket files, then releases it before printing. Readers do not take the lock. A reader sees either the previous file or the new file. Two updates of one Ticket can both succeed. The last rename is the file that remains. The index is repaired from the file on the next read. `updated_at` changes only when the stored frontmatter or body changes. Repeating the current status, with no other change, succeeds and does not rewrite the file.
