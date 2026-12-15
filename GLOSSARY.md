# Parkway

One person's parking lot for **Tickets**, kept outside git checkouts.

## Language

### Records

**Ticket**:
A unit of work owned by one **Repo**.
_Avoid_: issue, task, bug, note, card

**Repo**:
The short id the user chooses for one git remote. That remote has one **Repo**. The id is one or more ASCII letters.
_Avoid_: worktree, checkout, project

**Branch**:
The git branch on which a **Ticket** is worked. It comes into existence when the **Ticket** is **In progress**.
_Avoid_: worktree

**External ticket**:
The team-system record a change is expected to have. A **Ticket** may refer to one at any status.
_Avoid_: promotion, issue

**Ticket id**:
The identity of a **Ticket**: its **Repo** id, a **Suffix**, and a **Slug**, joined by hyphens.
_Avoid_: sequence, counter, filename

**Suffix**:
The random string minted for a **Ticket** when it is created. It is unique within that **Repo**, so two writers can create **Tickets** without coordinating.
_Avoid_: sequence, counter, hash

**Slug**:
The part of a **Ticket id** taken from the **Ticket**'s title at creation. It stays put when the title changes.
_Avoid_: title, filename

**Ticket file**:
The Markdown file for one **Ticket**. Until the op-log change lands, this file remains the record, and a direct edit is still visible to `pk show` and `pk search`.
_Avoid_: source of truth

**Op**:
An immutable record that a **Ticket** was created or that some of its fields changed. Planned for the op-log change and not implemented on this branch.
_Avoid_: edit, patch, commit

**Op log**:
The append-only sequence of **Ops**. It will be the record of how **Tickets** change once ADR 0002 lands. Until that change, the **Ticket file** remains the record.
_Avoid_: index, journal

**Actor**:
The local writer that will append an **Op** once the op log lands. Not implemented on this branch.
_Avoid_: user, agent, owner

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
