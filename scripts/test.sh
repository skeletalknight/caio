#!/usr/bin/env bash
# Runs the tests in parts at the same time, which mostly wait: scripts/test.sh [parts]
cd "$(dirname "$0")/.." || exit 1
parts=${1:-3} logs=$(mktemp -d)
for ((i = 1; i <= parts; i++)); do python3 -B tests/run.py "$i/$parts" > "$logs/$i" 2>&1 & done
wait
cat "$logs"/* | grep -v '^ok ' | grep -v '^$'
failed=$(cat "$logs"/* | grep -c '^FAIL') finished=$(cat "$logs"/* | grep -c ' passed, ')
rm -r "$logs"
[ "$failed" = 0 ] && [ "$finished" = "$parts" ]
