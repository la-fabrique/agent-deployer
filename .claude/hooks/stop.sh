#!/usr/bin/env bash
# Single safety net before the agent hands back, whatever tool wrote the files (Edit, Write or Bash).
# Exit code 2 hands stderr back to the agent. Only one retry: once relaunched by this hook (stop_hook_active), the
# agent hands back and the human gets the result through systemMessage.
set -uo pipefail
root="$(cd "$(dirname "$0")/../.." && pwd)"
active=$(jq -r 'if .stop_hook_active then "1" else "0" end')

changed=$(git -C "$root" status --porcelain --untracked-files=all | cut -c4- | sed 's/.* -> //')

# Only the Go packages changed since the last commit are checked; the remaining errors are reported by the check.
packages=()
while IFS= read -r file; do
    [[ "$file" =~ ^packages/([^/]+)/ ]] || continue
    pkg="${BASH_REMATCH[1]}"
    [ -f "$root/packages/$pkg/go.mod" ] || continue
    [[ "$file" == *.go && -f "$root/$file" ]] && gofmt -w "$root/$file" >/dev/null 2>&1
    [[ " ${packages[*]} " == *" $pkg "* ]] || packages+=("$pkg")
done <<<"$changed"

notify() { jq -nc --arg message "$1" '{systemMessage: $message}'; }
done_sound() { (pw-play --volume 0.3 "$root/.claude/sounds/peon-travail-termine.mp3" >/dev/null 2>&1 &); }

failures=""
if [ ${#packages[@]} -gt 0 ] && ! out=$("$root/scripts/check.sh" "${packages[@]}" 2>&1); then
    # Only the failing checks go back to the agent, to keep its context short.
    failures=$(echo "$out" | grep -v '^  ✓' | head -n 120)
fi

if [ -z "$failures" ]; then
    done_sound
    exit 0
fi
if [ "$active" = "1" ]; then
    notify "Checks still failing at the end of the task: $(echo "$failures" | head -n 20)"
    done_sound
    exit 0
fi
printf 'Checks failing (npm run check): fix them before finishing.\n%s\n' "$failures" >&2
exit 2
