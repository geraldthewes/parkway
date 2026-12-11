---
id: "pk.url-key"
skill: "correctness"
scope:
  - "internal/giturl/*.go"
  - "internal/registry/*.go"
  - "internal/cli/*.go"
level: "mandatory"
source: "docs/spec.md:85-104"
---

The stored spelling is the typed string. Sameness uses a comparison key: trim leading and trailing whitespace; if the string has no `://` and matches `[user@]host:path`, rewrite it to `ssh://[user@]host/path`; parse the result as a URL and reject a string that still has no scheme or host; lowercase the scheme and the host, leaving userinfo and the path's case as typed; drop a trailing `.git` from the path, then drop trailing slashes. The key is scheme, userinfo, host, port (empty when absent), and that path. Fragment and query are ignored. `git@github.com:org/jobforge.git`, `ssh://git@github.com/org/jobforge`, and `ssh://git@GitHub.com/org/jobforge/` are the same Repo. A different scheme, a different path case, or a different path is a different Repo.
