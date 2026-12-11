---
id: "pk.runtime-build"
skill: "practices"
scope:
  - "go.mod"
  - "go.sum"
  - "cmd/**/*.go"
level: "mandatory"
source: "docs/spec.md:30-34"
coverage_unit: "file"
---

Module path is `github.com/geraldthewes/parkway`. Binary name is `pk`. Go 1.27 or newer; as of 2026-12-10 the spec records 1.27.5 as the latest stable release, and the build uses the latest stable 1.27 patch at implementation time. `CGO_ENABLED=0`. The index uses `modernc.org/sqlite` v1.64.0, or a newer stable tag if one exists when implementing. Frontmatter is YAML via `gopkg.in/yaml.v3` at its latest stable release.
