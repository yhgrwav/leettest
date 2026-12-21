#!/usr/bin/env bash
# Lists English docs whose Russian source changed after the stamp line
# ("Translated from [docs/ru/X.md](...) at <sha>"). Exit 1 if any page is behind.
set -euo pipefail
cd "$(dirname "$0")/.."
stale=0
while IFS= read -r page; do
  rel=${page#docs/en/}
  src="docs/ru/$rel"
  [ -f "$src" ] || continue
  sha=$(grep -m1 'Translated from' "$page" | grep -o ' at [0-9a-f]\{7,\}' | head -1 | cut -d' ' -f3 || true)
  if [ -z "$sha" ]; then
    echo "no-stamp  $rel"; stale=1; continue
  fi
  if ! git cat-file -e "$sha^{commit}" 2>/dev/null; then
    echo "unknown-sha $rel ($sha)"; stale=1; continue
  fi
  if ! git diff --quiet "$sha" HEAD -- "$src"; then
    echo "stale     $rel (ru changed since $sha)"; stale=1
  fi
done < <(find docs/en -name '*.md' | sort)
if [ "$stale" -eq 0 ]; then echo "en: all pages current"; fi
exit "$stale"
