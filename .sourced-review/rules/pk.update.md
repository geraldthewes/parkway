---
id: "pk.update"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:443-474"
---

`pk update <id>` takes optional flags and requires at least one. `--title` replaces the title; empty or multi-line is `invalid`. `--status` is one of the four statuses. `--priority` is one of the four priorities, and `--priority=` clears it. `--type` is one of `build`, `chore`, `ci`, `docs`, `feat`, `fix`, `perf`, `refactor`, `revert`, `style`, or `test`; `Feat` is stored as `feat`, and `--type=` clears it. A type change is an update Op in `ops.jsonl`. `--add-tag` appends the tag on the Ticket if it is absent, is repeatable, and confirms a spelling the Repo does not have before any append. `--remove-tag` removes every equal tag from that Ticket, is repeatable, a missing tag is success, and it does not append `tag_delete`. `--branch` stores the name, and `--branch=` clears it. `--external-id` and `--external-url` store those values, and an empty value clears them. `--append` adds a Markdown chunk at the end of the body. Flags apply left to right. An omitted flag leaves the field alone. `--append` with an empty string is `invalid`. A tag that is empty or contains a newline is `invalid`. `--append` joins with a blank line when the body is non-empty: trim trailing whitespace on the existing body, write `\n\n`, then the chunk. The chunk is stored as given. The body text is kept when the flag is omitted. The file is re-projected from the log. JSON `data` is the show object.
