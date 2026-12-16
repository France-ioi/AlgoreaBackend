#!/bin/sh
# The segment before the first "." of an app/api Gherkin file is the operation
# and must match a sibling .go handler. A name like foo_bar.feature otherwise
# reads as the feature of an operation that does not exist.
set -eu

cd "$(git rev-parse --show-toplevel)"

violations=0
# git ls-files lists tracked paths only; stage renames before expecting a clean run.
files=$(git ls-files 'app/api' | grep '\.feature$' || true)

for file in $files; do
  dir=$(dirname "$file")
  base=$(basename "$file")
  prefix=${base%%.*}
  if [ ! -f "$dir/$prefix.go" ]; then
    printf '%s\n' "$file"
    violations=1
  fi
done

exit "$violations"
