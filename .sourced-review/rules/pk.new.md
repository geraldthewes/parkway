---
id: "pk.new"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:332-344"
---

`pk new <repo> <title>` requires a registered Repo. It creates the next Ticket as `open`, with an empty branch, unset priority, unset type, no tags, and the template body. The title is one argument, trimmed. An empty title is `invalid`. A title that contains a newline is `invalid`. When `git rev-parse --is-inside-work-tree` prints `true`, load every remote with `git remote get-url`. If none of those URLs share a comparison key with the Repo, warn and still create the Ticket: `warning: checkout remotes do not match <repo> (<git_url>)`. If git fails, or the directory is not a checkout, stay quiet. The checkout path and the current branch are not written onto the Ticket. JSON `data` is `{"ticket": <ticket>}` using the show object.
