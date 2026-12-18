---
id: "pk.index"
skill: "database"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:244-265"
---

`index.sqlite` is a cache. The Markdown files and `repos.toml` remain the records. The `tickets` table columns are `id`, `repo`, `seq`, `title`, `status`, `priority`, `type`, `tags`, `branch`, `external_id`, `external_url`, `created_at`, `updated_at`, `body`, `file_mtime_nsec`, and `file_size`, with the nullability and primary key in the spec. `tags` is a JSON array. `pk reindex` rebuilds this table from disk. Before `pk show`, `pk list`, `pk search`, `pk update`, `pk promote`, or `pk repo list` answers, Parkway stats each file in scope. A missing indexed file drops its row. A new file, or a file whose size or mtime differs, is parsed and upserted. Recency for ordering is the later of `updated_at` and the file mtime.
