---
id: "pk.status"
skill: "correctness"
scope:
  - "cmd/**/*.go"
  - "internal/**/*.go"
level: "mandatory"
source: "docs/spec.md:200-209"
---

New Tickets are `open`. Review is something a person does while the Ticket is Open. It is not a stored value. `open` means captured, and the work branch does not exist yet. `in-progress` means work has started; the git branch is created then, outside Parkway. `completed` means the change has merged, and it stays `completed`. `closed` means the work will not be done. Any status may be set from any other. Setting `external_id` does not change status. `completed` is allowed when `external_id` is unset. A status change leaves priority, type, tags, branch, and the external reference in place.
