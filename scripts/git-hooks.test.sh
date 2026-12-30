#!/usr/bin/env bash
set -euo pipefail
scripts=$(cd "$(dirname "$0")" && pwd)
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
mkdir "$root/repo" "$root/bin"
export PATH="$root/bin:$PATH" HOOK_TEST_LOG="$root/log" XDG_CACHE_HOME="$root/cache"
cd "$root/repo"
git init -q
git config user.email test@example.com
git config user.name Test
git remote add origin example:origin
printf committed > value.txt
printf '{}\n' > package.json
printf 'lockfileVersion: 9\n' > pnpm-lock.yaml
printf 'const old = 1\n' > removed.ts
printf 'const kept = 1\n' > kept.ts
printf 'package main\n' > kept.go
mkdir scripts
cp -- "$scripts/git-hooks.sh" scripts/
cp -- "$scripts/../lefthook.yml" .
git add . && git commit -qm initial
lefthook install
tip=$(git rev-parse HEAD)
printf staged > value.txt
git add value.txt
printf unstaged > value.txt
printf untracked > untracked.txt
for tool in vp go; do
  printf '#!/usr/bin/env bash\nif git rev-parse --git-dir >/dev/null 2>&1; then exit 1; fi\nprintf "%%s:%%s:%%s\\n" "${0##*/}" "$(< value.txt)" "$*" >> "$HOOK_TEST_LOG"\nprintf "%%s\\n" "$PWD" >> "$HOOK_TEST_LOG.snapshot"\n' > "$root/bin/$tool"
  chmod +x "$root/bin/$tool"
done
printf '%s\n' 'if [[ $1 == install ]]; then
  if [[ -f node_modules/install-id ]]; then
    printf "warm\n" >> "$HOOK_TEST_LOG.install"
  else
    printf "cold\n" >> "$HOOK_TEST_LOG.install"
    mkdir node_modules
    touch node_modules/install-id
  fi
fi' >> "$root/bin/vp"
: > "$HOOK_TEST_LOG"
git hook run pre-commit > "$root/output" 2>&1
[[ ! -s $HOOK_TEST_LOG ]]
grep -q 'unsupported' "$root/output"

printf 'const staged = 1\n' > 'new file.ts'
git add 'new file.ts'
git rm -q removed.ts
printf 'const unstaged = 1\n' > 'new file.ts'
printf 'const untracked = 1\n' > untracked.ts
git hook run pre-commit > "$root/output" 2>&1
grep -Fxq 'vp:staged:install --frozen-lockfile' "$HOOK_TEST_LOG"
grep -E '^vp:staged:fmt .* \./new file\.ts$' "$HOOK_TEST_LOG"
grep -E '^vp:staged:lint .* \./new file\.ts$' "$HOOK_TEST_LOG"
grep -Fxq 'vp:staged:run types:check' "$HOOK_TEST_LOG"
[[ $(wc -l < "$HOOK_TEST_LOG") -eq 4 ]]
[[ $(< 'new file.ts') == 'const unstaged = 1' && $(git show ':new file.ts') == 'const staged = 1' ]]
[[ $(< "$HOOK_TEST_LOG.install") == cold ]]
grep -Fq 'Checking: install' "$root/output"
printf '{"unstaged":true}\n' > package.json
git hook run pre-commit > "$root/output" 2>&1
[[ $(tail -n 1 "$HOOK_TEST_LOG.install") == warm ]]
git add package.json
git hook run pre-commit > "$root/output" 2>&1
[[ $(tail -n 1 "$HOOK_TEST_LOG.install") == cold ]]
git restore --staged --worktree -- package.json
git hook run pre-commit > "$root/output" 2>&1
[[ $(tail -n 1 "$HOOK_TEST_LOG.install") == cold ]]
[[ ! -e node_modules ]]

git restore --staged -- 'new file.ts'
: > "$HOOK_TEST_LOG"
git hook run pre-commit > "$root/output" 2>&1
[[ $(wc -l < "$HOOK_TEST_LOG") -eq 2 ]]
grep -Fxq 'vp:staged:run types:check' "$HOOK_TEST_LOG"
git restore --source=HEAD --staged --worktree -- removed.ts

printf 'package main\n' > new.go
git add new.go
printf 'package broken\n' > new.go
: > "$HOOK_TEST_LOG"
git hook run pre-commit > "$root/output" 2>&1
grep -Fxq 'go:staged:vet -mod=readonly ./...' "$HOOK_TEST_LOG"
grep -Fxq 'go:staged:build -mod=readonly ./...' "$HOOK_TEST_LOG"
[[ $(wc -l < "$HOOK_TEST_LOG") -eq 2 ]]
printf 'package  broken\n' > new.go
git add new.go
if git hook run pre-commit > "$root/output" 2>&1; then exit 1; fi
grep -q 'new.go' "$root/output"
git restore --staged -- new.go
printf 'if\n' > broken.sh
git add broken.sh
printf '#!/bin/bash\n' > broken.sh
if git hook run pre-commit > "$root/output" 2>&1; then exit 1; fi
grep -q 'syntax error' "$root/output"
git restore --staged -- broken.sh
: > "$HOOK_TEST_LOG"
run_pre_push() {
  git hook run --to-stdin=/dev/stdin pre-push -- "$@"
}
zero=0000000000000000000000000000000000000000
printf 'refs/heads/main %s refs/heads/main %s\n' "$tip" "$zero" | run_pre_push origin example:origin
grep -q 'vp:committed' "$HOOK_TEST_LOG"
grep -Fxq 'go:committed:build -mod=readonly ./...' "$HOOK_TEST_LOG"
grep -Fxq 'go:committed:vet -mod=readonly ./...' "$HOOK_TEST_LOG"
snapshot=$(tail -n 1 "$HOOK_TEST_LOG.snapshot")
[[ $snapshot == "$XDG_CACHE_HOME"/git-hook-snapshots/repo.*/snapshot ]]
[[ $(tail -n 1 "$HOOK_TEST_LOG.install") == warm ]]
[[ ! -e $snapshot ]]
: > "$HOOK_TEST_LOG"
printf 'bad input\n' | run_pre_push other example:other
[[ ! -s $HOOK_TEST_LOG ]]
if printf 'bad input\n' | run_pre_push origin example:origin; then exit 1; fi
printf '(delete) %s refs/heads/old %s\n' "$zero" "$tip" | run_pre_push origin example:origin
[[ ! -s $HOOK_TEST_LOG ]]
git tag -a v1 -m test
tag=$(git rev-parse v1)
printf 'refs/tags/v1 %s refs/tags/v1 %s\nrefs/heads/main %s refs/heads/main %s\n' "$tag" "$zero" "$tip" "$zero" | run_pre_push other example:origin
[[ $(wc -l < "$HOOK_TEST_LOG") -eq 5 ]]
[[ $(< value.txt) == unstaged && $(git show :value.txt) == staged && $(< untracked.txt) == untracked ]]
printf 'Focused hook tests passed\n'
