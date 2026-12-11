---
id: "pk.benchmark-ci"
skill: "practices"
scope:
  - "internal/**/*_test.go"
  - "cmd/**/*_test.go"
  - ".github/**"
level: "mandatory"
source: "docs/spec.md:251"
coverage_unit: "review"
---

Do not fail CI on a shared runner's wall clock for that latency target.
