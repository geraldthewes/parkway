---
name: pk
description: Run pk to park a Parkway Ticket. Use when the user names Parkway or pk, or asks to park, list, show, search, update, promote, tag, set the Type of a Ticket, or find a Repo's Ticket-file directory in the local store.
---

# pk

Run `pk` from `PATH`. Pass `--json` on every command. stdout is JSON. Exit 0 is success, including warnings. A warning is a stderr line `warning: …`. Exit 2 is usage. Exit 1 is any other failure. On `usage` or `invalid`, read the message and correct the arguments.

## Words

A **Ticket** is one unit of work in one **Repo**. The user chooses the **Repo** id: one or more ASCII letters (`jobforge`, `JF`).

Stored status is `open`, `in-progress`, `completed`, or `closed`. **Review** is the person deciding about an **Open** Ticket. Priority is `low`, `medium`, `high`, or `critical`.

**Type** is the optional Conventional Commits classification of the change: one of `build`, `chore`, `ci`, `docs`, `feat`, `fix`, `perf`, `refactor`, `revert`, `style`, `test`. `Feat` is stored as `feat`. Set Type with `pk update --type`. Filter Type with `--type`.

A **Tag** is a grouping name that belongs to one **Repo**. Matching is case-sensitive: `queue` and `Queue` are different Tags. Filter Tags with `pk list --tag`. Type and Tag are separate fields: a Tag spelled `fix` leaves Type unchanged.

The **Ticket id** is the whole string `pk new` prints, like `jobforge-k7m2qx4p-retry-storm`. Pass that id to later commands.

Change a **Ticket** with `pk update`. `pk show` rewrites the Markdown file from the log.

## Steps

1. Pick the **Repo**. If the user named one, use it. Otherwise run `pk repo list --json` and match a `git_url` to this checkout's `git remote get-url` output. `git@host:path` and `ssh://git@host/path` can be the same **Repo**. `https://` and `ssh://` are different. If nothing matches, ask for a letter-only id, then run `pk repo add <id> --git-url <url> --json` with the remote URL. On `conflict`, stop and report `error.message`.

2. Run the command they asked for. After Capture, set any Type or Tags the user named.

   - Capture: `pk new <repo> "<title>" --json`. The title is one line. The **Ticket** starts `open`, with Type unset and no Tags. If stderr warns the checkout remotes do not match, tell the user the **Ticket** was still created. When the user named a Type or Tags, set them next with `pk update` and the **Ticket id** `pk new` printed.
   - List: `pk list <repo> --json`. This defaults to `open` and `in-progress`. Add repeatable `--type <noun>` to keep Tickets of those Types. Add repeatable `--tag <tag>` to keep Tickets that carry those Tags.
   - Show: `pk show <id> --json`.
   - Search: `pk search "<query>" --json`. Add `--repo <repo>` when they named a **Repo**. Add repeatable `--type <noun>` to keep Tickets of those Types. The query text does not match Type. Exact Tag lookup is `pk list <repo> --tag <tag> --json`. When `pk search` is not enough, run `pk repo info <repo> --json`, then grep and read files under `data.repo.tickets_dir`. Change a **Ticket** with `pk update`. Fetch one **Ticket** from `pk` with `pk show`.
   - Update: `pk update <id> --json` plus at least one of `--title`, `--status`, `--priority`, `--type`, `--add-tag`, `--remove-tag`, `--branch`, `--external-id`, `--external-url`, `--append`. `--type=` clears Type. To add a Tag, run `pk tag list <repo> --json` and reuse a spelling the **Repo** already has. `--json --add-tag` of a new spelling fails and writes nothing. Ask the user to confirm that spelling, then run `pk tag create <repo> <tag> --json` and `--add-tag`.
   - Promote: `pk promote <id> --json`. This prints a payload and writes nothing. After an external tracker accepts it, record the reference with `pk update <id> --external-id <id> --external-url <url> --json`.
   - Tags: `pk tag list <repo> --json` prints the **Repo**'s **Tags**. `pk tag create <repo> <tag> --json` adds one spelling the user confirmed. `pk tag delete <repo> <tag> --json` removes one when no open or in-progress **Ticket** carries it. `pk list <repo> --tag <tag> --json` finds **Tickets** that carry it.

3. Stop when the command exits 0. Tell the user the **Ticket id** and the fields they asked for. On `not_found` or `parse`, report `error.message`.
