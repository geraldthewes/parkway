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
The Markdown file for one **Ticket**. It is a projection of the **Op log**. A direct edit does not change the **Ticket**, and `pk show` and `pk reindex` overwrite that hand edit.
_Avoid_: source of truth

**Op**:
An immutable record that a **Ticket** was created, that some of its fields changed, or that a **Repo** gained or lost a **Tag**, per ADR 0002 and ADR 0005.
_Avoid_: edit, patch, commit

**Op log**:
The append-only sequence of **Ops**. It is the record of the **Tickets** and of each **Repo**'s **Tags**, per ADR 0002 and ADR 0005. The **Ticket file** and `index.sqlite` are projections of it.
_Avoid_: index, journal

**Actor**:
The local writer that appends an **Op**. This is implemented, per ADR 0002. One id is stored in `$PARKWAY_HOME/actor`, created on the first **Op**, and it is not a **Ticket** field.
_Avoid_: user, agent, owner

**Priority**:
The optional urgency of a **Ticket**: low, medium, high, or critical.
_Avoid_: severity

**Tag**:
A grouping name that belongs to one **Repo** and is carried by that **Repo**'s **Tickets**, per ADR 0005. It remains in the **Repo** when no **Ticket** carries it, a **Ticket** can keep it after it has left the **Repo**, and the same spelling for another **Repo** is a different **Tag**.
_Avoid_: label, alias, default tag

**Type**:
The optional Conventional Commits classification of the change a **Ticket** describes. A **Ticket** has at most one, written in lowercase, and a **Tag** or a **Branch** name leaves it unchanged: `build` (build system or dependencies), `chore` (maintenance that does not change source or tests), `ci` (CI configuration), `docs` (documentation only), `feat` (a new feature), `fix` (a bug fix), `perf` (performance), `refactor` (neither a new feature nor a bug fix), `revert` (undoes an earlier change), `style` (formatting only), or `test` (tests only), a closed list per ADR 0006.
_Avoid_: kind, category, issue type, scope, breaking change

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
