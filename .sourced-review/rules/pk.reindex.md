---
id: "pk.reindex"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:421-427"
---

`pk reindex` rebuilds `index.sqlite` from `issues/`. A directory under `issues/` that is not a registered Repo is a `parse` error. A file whose name is not `<canonical-id>.md`, or whose frontmatter disagrees with that path, is a `parse` error. When a file's sequence is greater than or equal to that Repo's `next_id`, set `next_id` to sequence + 1 and add warning `counter_advanced`. JSON `data` is `{"tickets": <n>, "repos": <n>}`.
