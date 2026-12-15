# List and search order by updated_at

Status: Accepted

## Context

`pk list` and `pk search` need one order. File mtime changes when a file is copied or restored, even when the Ticket did not change.

## Decision

`pk list` and `pk search` order by `updated_at` descending, then id ascending. File mtime is not part of that order, because mtime is not a Ticket field and changes when a file is copied or restored without a Ticket update.

## Considered options

- Order by max(`updated_at`, mtime). Withdrawn: mtime is not a Ticket field and changes when a file is copied or restored without a Ticket update.

## Consequences

A copied or restored file does not move ahead of a Ticket with an older `updated_at`. Ties break by id ascending.
