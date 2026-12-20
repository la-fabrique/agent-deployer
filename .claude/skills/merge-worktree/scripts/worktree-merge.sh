#!/usr/bin/env bash
# Usage: .claude/skills/merge-worktree/scripts/worktree-merge.sh <worktree>   (folder name under .claude/worktrees/, or path)
# Nothing is deleted if a check or the merge fails.
set -euo pipefail

fail() { echo "✗ $*" >&2; exit 1; }

[ $# -eq 1 ] || fail "usage : npm run worktree:merge -- <worktree>"

root="$(cd "$(dirname "$0")/../../../.." && pwd)"
cd "$root"
[ "$(git rev-parse --path-format=absolute --git-common-dir)" = "$root/.git" ] || fail "à lancer depuis la copie principale ($root), pas depuis un worktree"

name="${1%/}"
name="${name##*/}"
wt="$root/.claude/worktrees/$name"
[ -d "$wt" ] || fail "worktree introuvable : $wt"
case "$PWD/" in "$wt"/*) fail "le répertoire courant est dans le worktree : sortir d'abord" ;; esac

branch="$(git worktree list --porcelain | awk -v wt="$wt" '$1 == "worktree" { cur = $2 } $1 == "branch" && cur == wt { sub("refs/heads/", "", $2); print $2 }')"
[ -n "$branch" ] || fail "aucune branche attachée à $wt (HEAD détachée ?)"

[ "$(git branch --show-current)" = main ] || fail "la copie principale n'est pas sur main"
[ -z "$(git -C "$wt" status --porcelain)" ] || fail "le worktree a des modifications non commitées :
$(git -C "$wt" status --short)"

# Lock set by a Claude Code session ("claude session … (pid N …)"): refused while it runs.
lock="$(git rev-parse --git-common-dir)/worktrees/$(basename "$(git -C "$wt" rev-parse --git-dir)")/locked"
if [ -f "$lock" ]; then
  pid="$(sed -n 's/.*(pid \([0-9]*\).*/\1/p' "$lock")"
  if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
    fail "worktree verrouillé par une session encore active (pid $pid) : la quitter d'abord ($(cat "$lock"))"
  fi
  [ -n "$pid" ] || fail "worktree verrouillé : $(cat "$lock")"
  git worktree unlock "$wt"
fi

# Containers mounting a volume from the worktree would break when it is deleted.
if command -v docker >/dev/null && ids="$(docker ps -q 2>/dev/null)" && [ -n "$ids" ]; then
  # shellcheck disable=SC2086 # space-separated id list, split on purpose
  mounted="$(docker inspect --format '{{.Name}}{{range .Mounts}} {{.Source}}{{end}}' $ids | grep -F " $wt" | cut -d' ' -f1 || true)"
  [ -z "$mounted" ] || fail "conteneurs lancés depuis le worktree (docker compose down, ou relancer la pile depuis la copie principale) :
$mounted"
fi

ahead="$(git rev-list --count "main..$branch")"
if [ "$ahead" -gt 0 ]; then
  echo "==> Fusion de $branch dans main ($ahead commit(s))"
  git log --oneline "main..$branch"
  if ! git merge --no-ff --no-edit "$branch"; then
    git rev-parse -q --verify MERGE_HEAD >/dev/null && git merge --abort
    fail "fusion impossible (conflit ou modifications locales de main sur les mêmes fichiers) : worktree conservé"
  fi
else
  echo "==> $branch n'a aucun commit absent de main : rien à fusionner"
fi

echo "==> Suppression du worktree $wt et de la branche $branch"
git worktree remove "$wt"
git branch -d "$branch"
git worktree prune
echo "✓ $branch intégrée à main ($(git log -1 --format='%h %s'))"
