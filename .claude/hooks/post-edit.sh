#!/usr/bin/env bash
# Fast checks only: tests and the full check run in the Stop hook. Exit code 2 hands stderr back to the agent.
set -uo pipefail
root="$(cd "$(dirname "$0")/../.." && pwd)"
file=$(jq -r '.tool_input.file_path // ""')
[ -n "$file" ] && [ -f "$file" ] || exit 0
rel="${file#"$root"/}"
[[ "$rel" =~ ^packages/([^/]+)/.*\.go$ ]] || exit 0
pkg="${BASH_REMATCH[1]}"
dir="$root/packages/$pkg"
[ -f "$dir/go.mod" ] || exit 0

gofmt -w "$file" >/dev/null 2>&1
if ! out=$(cd "$dir" && go vet ./... 2>&1 && go vet -tags=integration ./... 2>&1); then
    printf '✗ vet (go vet): packages/%s\n%s\nRules: .claude/rules/architecture.md and .claude/rules/go-service.md.\n' \
        "$pkg" "$out" | head -n 80 >&2
    exit 2
fi
exit 0
