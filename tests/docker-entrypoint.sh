#!/bin/bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT

export PATH="$tmp:$PATH" COMMAND_LOG="$tmp/commands"
export APP_ENV=production APP_KEY=test-key

printf '%s\n' '#!/bin/bash' 'printf "%s\n" "halo-cms $*" >> "$COMMAND_LOG"' > "$tmp/halo-cms"
printf '%s\n' '#!/bin/bash' 'exec sleep 60' > "$tmp/node"
chmod +x "$tmp/halo-cms" "$tmp/node"

bash "$root/docker-entrypoint.sh" serve --port 8000
[[ $(<"$COMMAND_LOG") == 'halo-cms serve --port 8000' ]]

bash "$root/docker-entrypoint.sh" migrate --force
[[ $(<"$COMMAND_LOG") == $'halo-cms serve --port 8000\nhalo-cms migrate --force' ]]

if APP_KEY= bash "$root/docker-entrypoint.sh" serve >"$tmp/output" 2>&1; then
    printf '%s\n' 'serve must reject a missing APP_KEY' >&2
    exit 1
fi
[[ $(<"$tmp/output") == 'Set APP_KEY before starting halo-cms.' ]]

if ! grep -Fq "'http://127.0.0.1:8000/up'" "$root/docker-compose.yml"; then
    printf '%s\n' 'Compose must check the Laravel Go health route.' >&2
    exit 1
fi
