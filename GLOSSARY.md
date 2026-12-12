# Parkway

One person's parking lot for **Tickets**, kept outside git checkouts.

## Language

### Records

**Ticket**:
A unit of work owned by one **Repo**.
_Avoid_: issue, task, bug, note, card

**Repo**:
The short id the user chooses for one git remote. That remote has one **Repo**.
_Avoid_: worktree, checkout, project

**Branch**:
The git branch on which a **Ticket** is worked. It comes into existence when the **Ticket** is **In progress**.
_Avoid_: worktree

**External ticket**:
The team-system record a change is expected to have. A **Ticket** may refer to one at any status.
_Avoid_: promotion, issue

**Ticket id**:
The identity of a **Ticket**, formed from its **Repo** id and a sequence number that is never reused.
_Avoid_: slug, filename

**Priority**:
The optional urgency of a **Ticket**: low, medium, high, or critical.
_Avoid_: severity

**Tag**:
A label set on a **Ticket**.
_Avoid_: default tag

### Status

**Open**:
A **Ticket** that is captured and still under **Review**.
_Avoid_: parked, ready, backlog

**Review**:
Deciding whether an **Open** **Ticket** should be worked or **Closed**.
_Avoid_: ready, triage

**In progress**:
A **Ticket** that is being worked on.
_Avoid_: promoted, active

**Completed**:
A **Ticket** whose change has merged.
_Avoid_: closed, done, archived

**Closed**:
A **Ticket** that will not be done.
_Avoid_: completed, archived, deleted
