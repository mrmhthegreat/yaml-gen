#!/usr/bin/env bash
# Prints the next version tag (e.g. v0.3.1) computed from Conventional Commits
# since the last v* tag, or nothing when there is nothing to release.
#   feat           -> minor      fix / perf -> patch
#   feat! / BREAKING CHANGE -> major (minor while the major version is 0)
set -euo pipefail
last=$(git tag --merged HEAD --list 'v[0-9]*' --sort=-v:refname | grep -v -- '-' | head -1 || true)
if [ -z "$last" ]; then range="HEAD"; base="0.0.0"; else range="$last..HEAD"; base="${last#v}"; fi
log=$(git log "$range" --format='%s%n%b%n---')
[ -z "$(git log "$range" --format=%H | head -1)" ] && exit 0
IFS=. read -r major minor patch <<<"$base"
bump=""
if grep -Eq '^[a-z]+(\([^)]*\))?!:|^BREAKING[ -]CHANGE' <<<"$log"; then
  [ "$major" -eq 0 ] && bump=minor || bump=major
elif grep -Eq '^feat(\([^)]*\))?:' <<<"$log"; then bump=minor
elif grep -Eq '^(fix|perf)(\([^)]*\))?:' <<<"$log"; then bump=patch
fi
[ -z "$bump" ] && exit 0
case $bump in
  major) echo "v$((major+1)).0.0" ;;
  minor) echo "v$major.$((minor+1)).0" ;;
  patch) echo "v$major.$minor.$((patch+1))" ;;
esac
