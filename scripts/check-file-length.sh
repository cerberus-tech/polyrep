#!/usr/bin/env bash
# Fail if listed Go files (or all module Go files) exceed MAX_LINES (default 200).
# Usage: check-file-length.sh [file ...]
set -euo pipefail

MAX_LINES="${MAX_LINES:-200}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

list_files() {
  if (($# > 0)); then
    printf '%s\n' "$@"
    return
  fi
  find . -name '*.go' -not -path './.git/*' -not -path './examples/*' | sed 's|^\./||' | sort
}

fail=0
while IFS= read -r file; do
  [[ -z "$file" ]] && continue
  case "$file" in
    examples/*) continue ;;
  esac
  [[ -f "$file" ]] || continue
  lines="$(wc -l <"$file" | tr -d ' ')"
  if ((lines > MAX_LINES)); then
    printf '%s: %s lines (max %s)\n' "$file" "$lines" "$MAX_LINES"
    fail=1
  fi
done < <(list_files "$@")

if ((fail)); then
  echo "error: one or more Go files exceed ${MAX_LINES} lines; split them before committing"
  exit 1
fi
echo "file length: ok (max ${MAX_LINES} lines)"
