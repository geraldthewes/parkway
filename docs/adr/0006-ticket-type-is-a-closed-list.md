# Ticket Type is a closed Conventional Commits list

Status: Accepted

## Context

A Ticket has a Conventional Commits type so the change it describes stays distinct from its status, its priority, and its tags. Conventional Commits 1.0.0 gives a required meaning only to `feat` and `fix`, allows every other type, and points at `@commitlint/config-conventional` for examples.

## Decision

Type is optional, and a Ticket has at most one. The stored noun is lowercase and is one of `build`, `chore`, `ci`, `docs`, `feat`, `fix`, `perf`, `refactor`, `revert`, `style`, and `test`. Scope and a breaking-change marker are outside Type.

## Considered options

- Accept any noun, as the spec allows. An open list is a second Tag, and a misspelling such as `feet` would be stored.
- Allow only `feat` and `fix`. The spec's examples, and the commitlint list it cites, also name `docs`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `style`, and `revert`.
- Require a Type on every Ticket. Capture happens before the change is classified, and `chore` would stand for unknown.

## Consequences

A Ticket already in the log stays without a Type until an update sets one. A Tag or a Branch name does not assign a Type. `revert` means the change undoes an earlier change, and the body holds what it undoes. `pk search` filters by Type and still has no priority filter.
