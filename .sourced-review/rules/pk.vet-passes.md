---
id: "pk.vet-passes"
skill: "practices"
scope:
  - "**/*.go"
  - "go.mod"
  - "go.sum"
level: "mandatory"
source: "docs/spec.md:37"
coverage_unit: "review"
check: "go-vet"
verification: "check"
---

`go vet ./...` passes before the work is called done.
