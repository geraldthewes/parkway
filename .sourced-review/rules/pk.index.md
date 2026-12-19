---
id: "pk.index"
skill: "database"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:250-286"
---

`index.sqlite` is a cache. `ops.jsonl` is the record of the Tickets and of each Repo's Tags. `repos.toml` remains the Repo registry. The `tickets` table columns are `id` TEXT PRIMARY KEY, `repo` TEXT NOT NULL, `title` TEXT NOT NULL, `status` TEXT NOT NULL, `priority` TEXT, `type` TEXT, `tags` TEXT NOT NULL, `branch` TEXT, `external_id` TEXT, `external_url` TEXT, `created_at` TEXT NOT NULL, `updated_at` TEXT NOT NULL, `body` TEXT NOT NULL, `file_mtime_nsec` INTEGER NOT NULL, and `file_size` INTEGER NOT NULL. When an existing `index.sqlite` lacks the `type` column, opening it adds the column with `ALTER TABLE tickets ADD COLUMN type TEXT`, and Tickets already in the log stay unset until an update sets one. `tags` is a JSON array. `file_mtime_nsec` and `file_size` record the projection file at the last index rebuild, or zero when that file is missing. They are not the freshness signal. `repo_tags` is the Repo's current Tags, one row per spelling. `pk reindex` rebuilds both tables from `ops.jsonl`. It does not add a Tag because a Ticket carries the spelling. Before `pk show`, `pk list`, `pk search`, `pk update`, `pk promote`, `pk tag list`, or `pk repo list` answers, Parkway compares `ops.jsonl` size and mtime with the index. A mismatch replays the log into the index. A missing log is size 0 and mtime 0. Ordering uses `updated_at` descending, then Ticket id byte order ascending. `pk show` and `pk reindex` also rewrite Ticket files. `pk list`, `pk search`, `pk update`, `pk promote`, and `pk tag list` do not rewrite files on that refresh. `pk update` still projects the Ticket it changes. `pk list`, `pk show`, `pk update`, and `pk search` stay under 50 ms for 5,000 Tickets on a local disk, aside from a cold `pk reindex`, or from `pk show`, `pk list`, `pk search`, `pk update`, `pk promote`, or `pk repo list` replaying the log when `ops.jsonl` size or mtime does not match the index. Ship a benchmark. Do not fail CI on a shared runner's wall clock.
