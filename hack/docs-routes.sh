#!/usr/bin/env sh
# Lists the pages of the built documentation website, one path per line,
# sorted. `mise run docs:routes` writes the list to docs/.routes.txt and
# `mise run docs:check` compares a fresh build with it, so a dependency update
# that moves pages to other URLs fails CI instead of breaking every link to
# the site.
set -eu

dist="docs/.vuepress/dist"
if [ ! -d "$dist" ]; then
  echo "$dist does not exist; run 'mise run docs:build' first." >&2
  exit 1
fi

cd "$dist"
find . -type f -name '*.html' | sed 's|^\./|/|' | LC_ALL=C sort
