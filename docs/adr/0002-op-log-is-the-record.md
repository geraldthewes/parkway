# The op log is the record

Status: Accepted

## Context

The Ticket file and `index.sqlite` can disagree after a crash or a hand edit. Later sync needs an ordered history of creates and updates, not a rewritten markdown file.

## Decision

`$PARKWAY_HOME/ops.jsonl` is the Ticket record. Each write appends one op, then projects that log onto `index.sqlite` and the markdown Ticket file. `pk repo add` still writes `repos.toml` only.

An op is `create` (`pk new`) or `update` (one op per `pk update`, with the flags in order, including `--status closed` and `--append`). There is no comment op and no close op. `created_at` is the create op's time. `updated_at` is the latest op's time. Times are UTC, second precision, written with a `Z` suffix. `op_id` and the actor are ULIDs. The actor is one id in `$PARKWAY_HOME/actor`, created on the first op, and it is not a Ticket field.

`pk show` returns the projected file bytes. `pk reindex` replays the log and rewrites the index and the Ticket files. A hand edit is overwritten on `pk show` or `pk reindex` and does not change the Ticket. A file under `issues/` that the log does not produce is a parse error. Reindex does not turn that file into an op and does not swap in a partial index.

After the op is durable (append and fsync), a failed file or index projection exits 1, keeps the op, and names the Ticket id. The next `pk list`, `pk search`, `pk show`, `pk update`, or `pk reindex` rebuilds a stale index from the log before answering. `pk show` and `pk reindex` also rewrite the Ticket file. `pk list`, `pk search`, `pk update`, and `pk promote` do not rewrite files. `pk update` applies to the log, ignoring hand edits.

Readers do not take the lock. A trailing partial log line with no newline is ignored. Per-field last-write-wins, hybrid logical clocks, `pk sync`, and `pk serve` wait.

## Considered options

- Keep the markdown file as the record. Hand edits and uncoordinated writers cannot be merged, and a crash between the file and the index has no ordered history to replay.
- Ingest a markdown file that has no op. Withdrawn: there is no legacy store, and a stray file must not become an op.

## Consequences

This decision is recorded here. The log itself is the next change. Until that change, the Ticket file remains the record, and a direct edit is still visible to `pk show` and `pk search`. After the log lands, acceptance test 17 is replaced: a direct edit does not change the Ticket.
