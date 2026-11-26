#!/usr/bin/env bash
# Check that every relative markdown link in docs/ (and the root README files) resolves.
# Usage: scripts/check-doc-links.sh [file-or-dir ...]   (default: docs README.md README.fr.md)
# Skips http(s), mailto and pure #anchor links. Anchors after a path are not checked.
set -euo pipefail
cd "$(dirname "$0")/.."

[ "$#" -gt 0 ] || set -- docs README.md README.fr.md
dead=0
while IFS= read -r file; do
  dir="$(dirname "$file")"
  while IFS= read -r link; do
    target="${link%%#*}"
    target="${target%%\?*}"
    case "$link" in http://*|https://*|mailto:*|'#'*|'') continue ;; esac
    [ -n "$target" ] || continue
    if [ ! -e "$dir/$target" ]; then
      echo "DEAD $file -> $link"
      dead=$((dead + 1))
    fi
  done < <(grep -oE '\]\([^) ]+\)' "$file" | sed -E 's/^\]\(//; s/\)$//')
done < <(find "$@" -name '*.md' -not -path '*/node_modules/*' | sort)

echo "$dead dead link(s)"
[ "$dead" -eq 0 ]
