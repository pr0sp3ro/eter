#!/bin/sh
set -eu

project_dir=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
build_dir=$(mktemp -d)
trap 'rm -rf "$build_dir"' EXIT
trap 'exit 1' HUP INT TERM

cd "$project_dir"
go build -o "$build_dir/eter" ./cmd/eter

mkdir -p "$HOME/.local/bin"
install -m 755 "$build_dir/eter" "$HOME/.local/bin/eter"
printf 'Installed eter to %s/.local/bin/eter\n' "$HOME"
