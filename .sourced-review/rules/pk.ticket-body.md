---
id: "pk.ticket-body"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:184-194"
---

The body is freeform Markdown. `templates/default.md` is body text only, and `pk new` copies it into the new file. If the template is missing, Parkway writes the built-in headings `## Context`, `## Technical Details & Observations`, and `## Tracker Promotion Draft`, and uses that text. Later edits may delete or rename those headings. Parkway does not validate the body.
