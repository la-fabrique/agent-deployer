#!/usr/bin/env bash
# Every static check of each Go package of packages/: format, vet (integration tests included), unit tests, file
# layout and size. Prints one line per check; exits non-zero when one fails. Arguments: package names (all by default).
set -uo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"

fail=0
step() {
    local label="$1"; shift
    local out
    if out=$("$@" 2>&1); then
        echo "  ✓ $label"
    else
        fail=1
        echo "  ✗ $label"
        echo "$out" | head -n 60 | sed 's/^/    /'
    fi
}

unformatted() { local files; files=$(gofmt -l .); [ -z "$files" ] || { echo "run npm run fix: $files"; return 1; }; }

go_files() { git ls-files --cached --others --exclude-standard -- '*.go'; }

# Go code lives in cmd/<binary>/main.go and in one level of internal/<package>/: the layout of a go-service.
layout() {
    local misplaced
    misplaced=$(go_files | grep -Ev '^(cmd/[^/]+/main\.go|internal/[^/]+/[^/]+\.go)$')
    [ -z "$misplaced" ] || { echo "outside cmd/<binary>/main.go and internal/<package>/*.go: $misplaced"; return 1; }
}

# 300 lines per file, 500 for a test file: a longer file mixes responsibilities.
size() {
    local over="" file lines max
    while IFS= read -r file; do
        [ -f "$file" ] || continue
        max=300
        [[ "$file" == *_test.go ]] && max=500
        lines=$(wc -l <"$file")
        [ "$lines" -le "$max" ] || over+="$file: $lines lines (max $max)"$'\n'
    done < <(go_files)
    [ -z "$over" ] || { printf '%s' "$over"; return 1; }
}

packages=("$@")
if [ ${#packages[@]} -eq 0 ]; then
    for module in "$root"/packages/*/go.mod; do packages+=("$(basename "$(dirname "$module")")"); done
fi

for package in "${packages[@]}"; do
    dir="$root/packages/$package"
    [ -f "$dir/go.mod" ] || { echo "==> $package: no go.mod in packages/$package"; fail=1; continue; }
    echo "==> packages/$package"
    cd "$dir" || exit 1
    step "format (gofmt)" unformatted
    step "vet (go vet)" go vet ./...
    step "vet, integration tests (go vet -tags=integration)" go vet -tags=integration ./...
    step "unit tests (go test)" go test ./...
    step "layout" layout
    step "size" size
done
exit $fail
