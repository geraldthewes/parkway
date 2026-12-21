# Repo info returns the Ticket file directory

Status: Accepted

Amends [ADR 0002](0002-op-log-is-the-record.md).

## Context

`pk search` is a case-insensitive AND of substrings over title, body, tags, and Ticket id. A coding agent sometimes needs to search a Repo's Ticket files with its own tools. Those files are projections of the Op log. ADR 0002 says a hand edit is overwritten on `pk show` or `pk reindex`, and readers do not take the lock.

## Decision

`pk repo info <repo>` returns one Repo's lookup, including the absolute directory of that Repo's Ticket files. Under `parkway.lock`, it replays the log when the index is stale, rejects a stray file in that Repo's directory, and rewrites every Ticket file in the Repo from the log. The Op log stays the record. File grep is a read of those projections. A Ticket change still goes through `pk`.

## Considered options

- Leave agents to guess `PARKWAY_HOME` and `issues/<repo>/`. A relative home, a missing directory, or a stale projection would send the agent at the wrong bytes.
- Extend `pk search` instead of exposing the directory. That keeps search inside `pk`, and it does not cover the cases that need an agent's own search.

## Consequences

`pk repo info` is a third rewrite path, and it takes the write lock. After it exits, the agent may read the rewritten files. `pk show` remains the way to fetch one Ticket from `pk`.
