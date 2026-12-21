# Build pk from this checkout, install it into the Go bin directory, and install the user skill.
install:
    #!/bin/sh
    set -eu

    if [ -z "${HOME-}" ]; then
      printf '%s\n' 'HOME is not set' >&2
      exit 1
    fi

    src="{{ justfile_directory() }}/.agents/skills/pk"
    if [ ! -f "${src}/SKILL.md" ]; then
      printf '%s\n' 'skill files are missing from this checkout' >&2
      exit 1
    fi

    CGO_ENABLED=0 go install ./cmd/pk

    skill_fail='pk is installed and the skill was not updated'
    agents=${HOME}/.agents/skills/pk
    claude=${HOME}/.claude/skills/pk
    stage=${HOME}/.agents/skills/.pk.new

    # Keep this helper identical to unlock_tree in install.sh.
    unlock_tree() {
      if [ -d "$1" ] && [ ! -L "$1" ]; then
        chmod -R u+w "$1" || return 1
      fi
      return 0
    }

    mkdir -p "${HOME}/.agents/skills" "${HOME}/.claude/skills" || {
      printf '%s\n' "$skill_fail" >&2
      exit 1
    }
    unlock_tree "$stage" || {
      printf '%s\n' "$skill_fail" >&2
      exit 1
    }
    rm -rf "$stage" || {
      printf '%s\n' "$skill_fail" >&2
      exit 1
    }
    if ! cp -R "$src" "$stage"; then
      unlock_tree "$stage" || {
        printf '%s\n' "$skill_fail" >&2
        exit 1
      }
      rm -rf "$stage"
      printf '%s\n' "$skill_fail" >&2
      exit 1
    fi
    if ! unlock_tree "$stage"; then
      printf '%s\n' "$skill_fail" >&2
      exit 1
    fi
    if [ -e "$agents" ] || [ -L "$agents" ]; then
      if ! unlock_tree "$agents" || ! rm -rf "$agents"; then
        unlock_tree "$stage" || {
          printf '%s\n' "$skill_fail" >&2
          exit 1
        }
        rm -rf "$stage"
        printf '%s\n' "$skill_fail" >&2
        exit 1
      fi
    fi
    if ! mv "$stage" "$agents"; then
      printf '%s\n' "$skill_fail" >&2
      exit 1
    fi
    if [ -e "$claude" ] || [ -L "$claude" ]; then
      if ! rm -rf "$claude"; then
        printf '%s\n' "$skill_fail" >&2
        exit 1
      fi
    fi
    if ! ln -s "$agents" "$claude"; then
      printf '%s\n' "$skill_fail" >&2
      exit 1
    fi
