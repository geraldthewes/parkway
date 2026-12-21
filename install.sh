#!/bin/sh
# Install pk and the pk skill from the main branch.
# Linux and macOS. Requires Go 1.27.5 or newer, and Git, on PATH.
#   curl -fsSL https://raw.githubusercontent.com/geraldthewes/parkway/main/install.sh | sh
set -eu

need_go='Install Go 1.27.5 or newer from https://go.dev/dl/'
skill_fail='pk is installed and the skill was not updated'
module=github.com/geraldthewes/parkway

# take_digits reads a leading integer from $v into $num.
take_digits() {
  num=''
  while [ -n "$v" ]; do
    c=$(printf '%.1s' "$v")
    case $c in
      [0-9]) num=${num}${c}; v=${v#?} ;;
      *) break ;;
    esac
  done
}

# go_at_least_1275 returns 0 when $1 is Go 1.27.5 or newer.
# A pre-release suffix on exactly 1.27.5 is older. A missing patch is 0,
# so 1.28rc1 qualifies and 1.27rc1 does not.
go_at_least_1275() {
  v=$1
  take_digits
  major=$num
  if [ -z "$major" ]; then
    return 1
  fi
  if [ "$(printf '%.1s' "$v")" != '.' ]; then
    return 1
  fi
  v=${v#.}
  take_digits
  minor=$num
  if [ -z "$minor" ]; then
    return 1
  fi
  patch=0
  if [ "$(printf '%.1s' "$v")" = '.' ]; then
    v=${v#.}
    take_digits
    if [ -z "$num" ]; then
      return 1
    fi
    patch=$num
  fi
  if [ "$major" -lt 1 ]; then
    return 1
  fi
  if [ "$major" -eq 1 ] && [ "$minor" -lt 27 ]; then
    return 1
  fi
  if [ "$major" -eq 1 ] && [ "$minor" -eq 27 ] && [ "$patch" -lt 5 ]; then
    return 1
  fi
  if [ "$major" -eq 1 ] && [ "$minor" -eq 27 ] && [ "$patch" -eq 5 ] && [ -n "$v" ]; then
    return 1
  fi
  return 0
}

# unlock_tree adds owner write permission to a real directory tree.
# Go module cache files are read-only, and cp -R keeps those modes.
# A symlink is left alone so chmod does not follow it.
# Keep this helper identical to unlock_tree in the justfile install recipe.
unlock_tree() {
  if [ -d "$1" ] && [ ! -L "$1" ]; then
    chmod -R u+w "$1" || return 1
  fi
  return 0
}

# json_string prints the first JSON string value of key $1 in $info.
json_string() {
  key=$1
  rest=$info
  label='"'"$key"'"'
  while [ -n "$rest" ]; do
    line=${rest%%"$nl"*}
    case $rest in
      *"$nl"*) rest=${rest#*"$nl"} ;;
      *) rest='' ;;
    esac
    case $line in
      *"$label":\ \"*)
        value=${line#*"$label": \"}
        value=${value%%\"*}
        printf '%s\n' "$value"
        return 0
        ;;
    esac
  done
  return 1
}

if [ -z "${HOME-}" ]; then
  printf '%s\n' 'HOME is not set' >&2
  exit 1
fi

if ! command -v go >/dev/null 2>&1; then
  printf '%s\n' "$need_go" >&2
  exit 1
fi

line=$(go version) || {
  printf '%s\n' "$need_go" >&2
  exit 1
}
set -f
# shellcheck disable=SC2086
set -- $line
set +f
raw=${3-}
case ${raw-} in
  go[0-9]*) num=${raw#go} ;;
  *)
    printf '%s\n' "$need_go" >&2
    exit 1
    ;;
esac
if ! go_at_least_1275 "$num"; then
  printf '%s\n' "$need_go" >&2
  exit 1
fi

# go list -m leaves Dir empty until the zip is extracted. go mod download
# resolves main once and prints Version and Dir for that snapshot.
# proxy.golang.org can keep serving an older main after GitHub has moved,
# so this lookup talks to the origin. Dependencies still use the user's proxy.
nl='
'
info=$(GOPROXY=direct go mod download -json "${module}@main") || exit 1
version=$(json_string Version) || {
  printf '%s\n' 'go returned an unusable version' >&2
  exit 1
}
moddir=$(json_string Dir) || {
  printf '%s\n' 'go returned an unusable module directory' >&2
  exit 1
}
case $version in
  ''|*[!A-Za-z0-9._+-]*)
    printf '%s\n' 'go returned an unusable version' >&2
    exit 1
    ;;
esac
case $moddir in
  /*) ;;
  *)
    printf '%s\n' 'go returned an unusable module directory' >&2
    exit 1
    ;;
esac
case $moddir in
  *[[:space:]]*|*"$nl"*)
    printf '%s\n' 'go returned an unusable module directory' >&2
    exit 1
    ;;
esac

src=${moddir}/.agents/skills/pk
if [ ! -f "${src}/SKILL.md" ]; then
  printf '%s\n' 'skill files are missing from the downloaded module' >&2
  exit 1
fi

CGO_ENABLED=0 go install "${module}/cmd/pk@${version}" || exit 1

gobin=$(go env GOBIN) || exit 1
if [ -z "$gobin" ]; then
  gopath=$(go env GOPATH) || exit 1
  case $gopath in
    '')
      printf '%s\n' 'go returned an empty GOPATH' >&2
      exit 1
      ;;
    *:*) gobin=${gopath%%:*}/bin ;;
    *) gobin=${gopath}/bin ;;
  esac
fi

agents=${HOME}/.agents/skills/pk
claude=${HOME}/.claude/skills/pk
stage=${HOME}/.agents/skills/.pk.new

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

on_path=0
rest=${PATH-}
while [ -n "$rest" ]; do
  dir=${rest%%:*}
  case $rest in
    *:*) rest=${rest#*:} ;;
    *) rest='' ;;
  esac
  if [ "$dir" = "$gobin" ]; then
    on_path=1
    break
  fi
done

printf '%s\n' "${gobin}/pk"
if [ "$on_path" -eq 0 ]; then
  printf 'export PATH="%s:%s"\n' "$gobin" "\$PATH"
fi
printf '%s\n' "$agents"
printf '%s\n' "$claude"
