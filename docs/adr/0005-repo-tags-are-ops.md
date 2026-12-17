# Repo Tags are Ops

Status: Accepted

Amends [ADR 0002](0002-op-log-is-the-record.md).

## Context

A Tag groups one Repo's Tickets, such as a feature or a subsystem. A mistyped or synonymous spelling was stored as soon as it was typed. Those Tags also have to be distributed later. ADR 0002 keeps `pk sync`, per-field last-write-wins, and hybrid logical clocks for later, and it says the Op log is the Ticket record. A Tag can exist when no Ticket carries it, and a Ticket can keep a spelling after the Tag has left the Repo, so membership is not a Ticket field.

## Decision

The Op log is the record of each Repo's Tags as well as of the Tickets. `tag_create` and `tag_delete` are Ops in the same `ops.jsonl`. They carry `repo` and `tag` and no Ticket id. `v` stays 1. A line that includes a Ticket id or omits `tag` is a parse error. Delete appends a new Op. It does not erase the create.

Replay gives the Repo the Tag when the latest Op for that exact spelling is `tag_create`. An extra create or delete is not a parse error. Replay does not add a Tag because a Ticket carries the spelling, and it does not take a spelling off a Ticket. A Tag Op whose Repo is not registered is a parse error. `pk reindex` rebuilds the Repo's Tags from these Ops. `repos.toml` stays the Repo registry, and `pk repo add` still appends no Op.

A Tag belongs to one Repo. The same spelling on another Repo is a different Tag. A second spelling is a second Tag. Matching is case-sensitive. The Repo keeps a Tag when no Ticket carries it.

Creating a Tag is explicit. `pk tag create` appends `tag_create` and does not ask. If the Repo already has the Tag, it appends nothing. `pk update --add-tag` of a spelling the Repo does not have asks `Do you want to create new tag <tag> yes/no` when stdin is a terminal and the command did not pass `--json`. Otherwise it fails and appends nothing. The answers are `yes` and `no`. A `no` appends nothing, and the other flags in that command do not apply. One question is asked per distinct new spelling, before any append.

`pk tag delete` appends `tag_delete` only when no Open or In progress Ticket carries the Tag. Completed and Closed Tickets keep the spelling. A live Ticket makes the delete a conflict and appends nothing. A Tag the Repo does not have is not found and appends nothing. `--remove-tag` changes that one Ticket and does not append `tag_delete`. `pk new` still creates a Ticket with no Tags.

When one command both creates Tags and changes a Ticket, it appends the `tag_create` Ops first, then one Ticket update Op if the Ticket changed. `updated_at` moves only with that Ticket Op. A `tag_create` that is already durable stays if the Ticket append fails.

Exact lookup is `pk list <repo> --tag`. It reads Ticket rows. There is no Tag index. `pk search` stays a text search. `pk sync`, per-field last-write-wins, hybrid logical clocks, and `pk serve` stay deferred. These Ops are the history a later sync will ship.

## Considered options

- Keep Tags as strings on Tickets only. Withdrawn: a typo becomes a second grouping, and a Tag that no Ticket carries has no record to sync.
- Keep the Repo's Tags outside the Op log. Withdrawn: distribution needs the same ordered history as Ticket changes.
- Make a second spelling an alias. Withdrawn: confirming a new spelling creates a distinct Tag.
- Clear the Tag off Completed and Closed Tickets on delete. Withdrawn: delete takes the Tag off the Repo and leaves the spelling on Tickets that already carry it.
- Decide merge rules in this ADR. Withdrawn: ADR 0002 already defers `pk sync`.

## Consequences

An Op may have no Ticket id. A Ticket can carry a spelling that `pk tag list` does not print, and `pk list --tag` still matches it. A status change leaves that spelling in place. An agent or `--json` cannot confirm a new Tag. `pk tag create` is that path.
