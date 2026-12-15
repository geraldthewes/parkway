# The installed skill lives in the user agents directory

Status: Accepted

## Context

Claude Code, Codex, OpenCode, and Grok do not share one user skill directory. Codex reads `~/.agents/skills`. Claude Code reads `~/.claude/skills` and follows a symlink there. OpenCode and Grok read `~/.agents/skills`.

## Decision

The installer writes the skill files to `~/.agents/skills/pk` and points `~/.claude/skills/pk` at that directory. It leaves `~/.codex/skills`, `~/.grok/skills`, and `~/.config/opencode/skills` alone.

## Considered options

- Copy the skill into each agent's directory. Four copies drift apart on the next install.
- Write only `~/.claude/skills/pk`. Codex does not read that directory.

## Consequences

A re-run replaces `~/.agents/skills/pk` and resets the Claude symlink. Inside a Parkway checkout the project skill still wins. An existing `~/.codex/skills/pk` can appear beside the installed skill in Codex.
