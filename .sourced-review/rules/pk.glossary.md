---
id: "pk.glossary"
skill: "practices"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
  - "README.md"
  - "docs/spec.md"
level: "mandatory"
source: "GLOSSARY.md:9-85"
coverage_unit: "file"
exceptions:
  - "The stored status values are `open`, `in-progress`, `completed`, and `closed`, and Review is not a stored value."
  - "The command name `pk promote` is required."
  - "The spec uses checkout for the git working directory where `pk new` compares remotes; that directory is not a Repo."
  - "Code that builds `issues/<repo>/<canonical-id>.md` may name that path; the Ticket id stays the canonical id."
  - "Naming a rejected synonym in order to forbid it is the glossary avoid-list and the spec's difference table."
---

Use the glossary's terms. Ticket, not issue, task, bug, note, or card. Repo, not worktree, checkout, or project. A Repo id is one or more ASCII letters. Branch, not worktree. External ticket, not promotion or issue. Ticket id is its Repo id, a Suffix, and a Slug, joined by hyphens, not sequence, counter, or filename. Suffix and Slug are named terms. The Op log (`ops.jsonl`) is the record of Tickets and of each Repo's Tags, per ADR 0002 as amended by ADR 0005. The Ticket file is a projection of that log; a direct edit does not change the Ticket. Op, Op log, and Actor are implemented. Priority is the optional urgency low, medium, high, or critical, not severity. Type is the optional Conventional Commits classification, at most one of build, chore, ci, docs, feat, fix, perf, refactor, revert, style, or test, written in lowercase, a closed list per ADR 0006, not kind, category, issue type, scope, or breaking change. Tag, not label or default tag. Open, not parked, ready, or backlog. Review is deciding whether an Open Ticket should be worked or Closed, not ready or triage. In progress, not promoted or active. Completed, not closed, done, or archived. Closed, not completed, archived, or deleted.
