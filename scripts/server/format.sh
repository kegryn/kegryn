#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../../server"

# Keep generated bindings under gofmt, but leave line wrapping to their generators.
wrap() {
  go run github.com/golangci/golines@v0.16.1 \
    --base-formatter=gofmt --ignore-generated --max-len=110 "$@" cmd internal pkg
}

case "${1:---check}" in
  --write)
    gofmt -w .
    wrap --write-output
    ;;
  --check)
    unformatted=$(gofmt -l .)
    unwrapped=$(wrap --list-files)
    if [[ -n "$unformatted$unwrapped" ]]; then
      printf '%s\n' "$unformatted" "$unwrapped" | sed '/^$/d' | sort -u
      echo 'Run bash scripts/server/format.sh --write from the repository root.' >&2
      exit 1
    fi
    ;;
  *)
    echo "Usage: $0 [--check|--write]" >&2
    exit 2
    ;;
esac
