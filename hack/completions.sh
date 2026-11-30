#!/usr/bin/env sh
# Generates the shell completion scripts that GoReleaser packs into the release
# archives and the Homebrew cask installs. Run by the before hook in
# .goreleaser.yaml; the output directory is gitignored.
set -eu

rm -rf completions
mkdir completions

# Built once and run four times; `go run` would link the binary for each shell.
bin="$(mktemp -d)"
trap 'rm -rf "$bin"' EXIT
go build -o "$bin/unifi" ./cmd/unifi

for shell in bash zsh fish powershell; do
  "$bin/unifi" completion "$shell" > "completions/unifi.$shell"
done
