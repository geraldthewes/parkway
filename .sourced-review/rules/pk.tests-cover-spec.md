---
id: "pk.tests-cover-spec"
skill: "tests"
scope:
  - "internal/**/*_test.go"
  - "cmd/**/*_test.go"
level: "mandatory"
source: "docs/spec.md:37"
coverage_unit: "file"
---

Behavior in the spec is covered by those tests. Tests use a temporary `PARKWAY_HOME`. Tests do not touch the network or the developer's real home directory.
