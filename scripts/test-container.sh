#!/usr/bin/env bash

set -euo pipefail

if [[ $(uname -s) != Darwin ]]; then
  printf 'Apple Container testing requires macOS.\n' >&2
  exit 2
fi
if [[ $(uname -m) != arm64 ]]; then
  printf 'Apple Container testing requires Apple Silicon.\n' >&2
  exit 2
fi
os_major=$(sw_vers -productVersion | cut -d. -f1)
if (( os_major < 26 )); then
  printf 'Apple Container requires macOS 26 or newer; this Mac has macOS %s.\n' "$(sw_vers -productVersion)" >&2
  exit 2
fi
if ! command -v container >/dev/null 2>&1; then
  printf 'Apple Container is not installed. Run: brew install container\n' >&2
  exit 2
fi

container system status >/dev/null 2>&1 || container system start
container run --rm \
  --volume "$PWD:/src" \
  --workdir /src \
  golang:1.27.4 \
  /bin/sh -c 'go test ./... && go vet ./...'
