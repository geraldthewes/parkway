# Parkway

Parkway is one person's local CLI and store for **Tickets**, kept outside git checkouts. A **Ticket** is a unit of work owned by one **Repo**. A **Repo** is the short id the user chooses for one git remote.

The contract is [docs/spec.md](docs/spec.md). The nouns are [GLOSSARY.md](GLOSSARY.md).

## Install

Linux and macOS. Go 1.27.5 or newer, and Git, must already be on `PATH`.

```sh
curl -fsSL https://raw.githubusercontent.com/geraldthewes/parkway/main/install.sh | sh
```

This builds `pk` from the `main` branch into the Go bin directory: `GOBIN` when it is set, otherwise the first entry of `GOPATH` plus `/bin` (`~/go/bin` when `GOPATH` is unset). It installs the skill at `~/.agents/skills/pk` and links `~/.claude/skills/pk` to that directory. Claude Code, Codex, OpenCode, and Grok read one of those paths.

The installer fetches `main` from GitHub. The public module proxy can keep serving an older `main` after GitHub has moved, and that snapshot can be missing the skill.

## Build

Go 1.27.5. Module `github.com/geraldthewes/parkway`. From a checkout, [just](https://github.com/casey/just) builds `pk` and installs it into the Go bin directory: `GOBIN` when it is set, otherwise the first entry of `GOPATH` plus `/bin`. It installs the skill at `~/.agents/skills/pk` and links `~/.claude/skills/pk` to that directory.

```sh
just install
```

To build `./pk` in the checkout without installing:

```sh
CGO_ENABLED=0 go build -o pk ./cmd/pk
```

## PARKWAY_HOME

`PARKWAY_HOME` is the store. It defaults to `~/.parkway` and is created on the first write. `ops.jsonl` is the record of the **Tickets** and of each **Repo**'s **Tags**. The Markdown files under `issues/` and `index.sqlite` are projections of that log. `repos.toml` is the **Repo** registry.

## Commands

- `repo add`
- `repo list`
- `repo info`
- `new`
- `list`
- `show`
- `update`
- `tag create`
- `tag list`
- `tag delete`
- `search`
- `promote`
- `reindex`

`pk new --json` and `pk show --json` put the show object on `data.ticket`. `pk update --json` puts that same show object on `data`. The envelopes are in [docs/spec.md](docs/spec.md).

A **Ticket** may carry a **Type**, one lowercase Conventional Commits noun from the closed list in [GLOSSARY.md](GLOSSARY.md). `pk new` leaves it unset. `pk update --type` records the change in `ops.jsonl`. `pk list` and `pk search` take `--type`.
