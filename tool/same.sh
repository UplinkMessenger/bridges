#!/bin/sh
# guard.go is the same file in every helper, seal.go in every helper that keeps a session file and life.go in every one
# that answers `ping`: says which are not.
set -eu
cd "$(dirname "$0")/.."
bad=0
for n in guard.go guard_test.go seal.go seal_test.go life.go life_test.go; do
	for f in */$n; do cmp -s "discord/$n" "$f" || { echo "$f is not discord/$n"; bad=1; }; done
done
for d in */go.mod; do [ -f "$(dirname "$d")/guard.go" ] || { echo "$(dirname "$d") has no guard.go"; bad=1; }; done
exit $bad
