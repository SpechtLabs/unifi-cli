#!/usr/bin/env sh
# Generates the shell completion scripts that GoReleaser packs into the release
# archives and the Homebrew cask installs. Run by the before hook in
# .goreleaser.yaml; the output directory is gitignored.
set -eu

rm -rf completions
mkdir completions

for shell in bash zsh fish powershell; do
  go run ./cmd/unifi completion "$shell" > "completions/unifi.$shell"
done
