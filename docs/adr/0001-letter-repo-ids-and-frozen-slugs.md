# Letter-only Repo ids and a frozen slug

Status: Accepted

## Context

A shared integer counter cannot mint Ticket ids when two writers are not coordinating. A slug in the id makes the ticket recognizable, and a hyphen in that slug collides with a hyphen in the Repo id if the parser splits on the last hyphen.

## Decision

A Repo id matches `^[A-Za-z]+$`. Digits, `.`, `_`, and `-` are rejected, both on `pk repo add` and when `repos.toml` is read. `JF` and `jf` stay two Repos. The first hyphen in a Ticket id is the Repo boundary.

A Ticket id is `{repo}-{suffix}-{slug}`.

- The suffix is 8 lowercase Crockford base32 characters (`0-9` and `a-z` without `i`, `l`, `o`, `u`) from `crypto/rand`. If that file already exists, mint another suffix.
- The slug is derived from the title at creation and does not change when `pk update --title` runs.
- Commands require the full id. `jobforge-1` and `jobforge-0001` are invalid. There is no sequence and no alias.

## Considered options

- Keep hyphenated Repo ids and parse by the longest registered prefix. Withdrawn: two grammatical Repo ids can share a prefix, and an unregistered id would still be ambiguous.
- Use a ULID as the whole id. The slug is part of the id so a person can recognize the ticket from the id alone.
- Keep sequence ids alongside the new form. There is no existing store to migrate.

## Consequences

`job-forge` is not a valid Repo id. Ordering by id is byte order of the canonical id, not an integer. The file name is the Ticket id, so a title change does not rename the file.
