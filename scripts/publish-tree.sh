#!/usr/bin/env bash
# Exports the present state as a new repository with a single commit, for publishing without the history:
#   scripts/publish-tree.sh <empty directory>
set -euo pipefail
[ $# = 1 ] || { sed -n '2,3p' "$0" >&2; exit 1; }
to=$1
cd "$(dirname "$0")/.."
[ -z "$(git status --porcelain)" ] || { echo "There are changes that are not committed." >&2; exit 1; }
mkdir -p "$to"
[ -z "$(ls -A "$to")" ] || { echo "$to is not empty." >&2; exit 1; }
git archive HEAD | tar -x -C "$to"
git -C "$to" init -q -b main
git -C "$to" add -A
echo "Exported to $to. Set user.name and user.email there, then commit."
