#!/usr/bin/env bash
# Fails when the commits not yet pushed are too large to review.
set -euo pipefail

maximum_files=10
maximum_go_lines=300
range=origin/main..HEAD

if ! git rev-parse --verify --quiet origin/main >/dev/null; then
	echo "size: origin/main not found, so there is nothing to compare with; fetch it first" >&2
	exit 1
fi

changed_files=$(git diff --name-only "$range" -- ':!go.sum' ':!*testdata/*' | wc -l)
added_go_lines=$(git diff --numstat "$range" -- '*.go' ':!*_test.go' | awk '{total+=$1} END {print total+0}')

echo "size: $changed_files changed files (maximum $maximum_files)"
echo "size: $added_go_lines added lines of Go (maximum $maximum_go_lines)"

if ((changed_files > maximum_files || added_go_lines > maximum_go_lines)); then
	echo "size: the commits not yet pushed are too large; split them" >&2
	exit 1
fi
