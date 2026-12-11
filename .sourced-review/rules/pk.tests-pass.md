---
id: "pk.tests-pass"
skill: "tests"
scope:
  - "**/*.go"
  - "go.mod"
  - "go.sum"
level: "mandatory"
source: "docs/spec.md:37"
coverage_unit: "review"
check: "go-test"
verification: "check"
---

`go test ./...` passes before the work is called done.
