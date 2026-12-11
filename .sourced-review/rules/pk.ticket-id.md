---
id: "pk.ticket-id"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:118-140"
---

A Ticket id is `{repo}-{sequence}`. The sequence is the trailing hyphen and the digits after it, so `job-forge-10000` is Repo `job-forge`, sequence `10000`. `jobforge-0001` and `jobforge-1` are the same Ticket. The canonical id zero-pads sequences below 10000 to four digits, then uses the full decimal form (`1` → `jobforge-0001`, `9999` → `jobforge-9999`, `10000` → `jobforge-10000`). Commands accept any all-digit spelling of the same integer. Every id they print is canonical. Ordering by id uses the integer, never the filename. The file path is `issues/<repo>/<canonical-id>.md`. Under the lock, allocation reads `next_id` as `N`, writes `next_id = N+1` to `repos.toml` before creating the file, writes the Ticket file for `N`, then updates the index. If the file write fails, `N` is still consumed and a later `pk new` receives `N+1`. `pk reindex` advances `next_id` when it sees a file whose sequence is greater than or equal to `next_id`, and it never lowers the counter. Deleting a file by hand does not return the id to the pool.
