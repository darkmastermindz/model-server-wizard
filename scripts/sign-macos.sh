#!/usr/bin/env bash

set -euo pipefail

archive=${1:?usage: scripts/sign-macos.sh ARCHIVE}
: "${MACOS_SIGNING_IDENTITY:?set MACOS_SIGNING_IDENTITY}"

work_dir=$(mktemp -d)
trap 'rm -rf "$work_dir"' EXIT
tar -xzf "$archive" -C "$work_dir"
binary=$(find "$work_dir" -type f -path '*/bin/model-server-wizard' -print -quit)
if [[ -z "$binary" ]]; then
  printf 'model-server-wizard binary not found in %s\n' "$archive" >&2
  exit 1
fi

codesign --force --timestamp --options runtime \
  --sign "$MACOS_SIGNING_IDENTITY" "$binary"
codesign --verify --deep --strict --verbose=2 "$binary"

if [[ -n "${APPLE_ID:-}" && -n "${APPLE_TEAM_ID:-}" && -n "${APPLE_APP_PASSWORD:-}" ]]; then
  notarize_dir=$(mktemp -d)
  trap 'rm -rf "$work_dir" "$notarize_dir"' EXIT
  ditto -c -k --sequesterRsrc --keepParent "$binary" "$notarize_dir/model-server-wizard.zip"
  xcrun notarytool submit "$notarize_dir/model-server-wizard.zip" \
    --apple-id "$APPLE_ID" \
    --team-id "$APPLE_TEAM_ID" \
    --password "$APPLE_APP_PASSWORD" \
    --wait
fi

package_dir=$(basename "$(find "$work_dir" -mindepth 1 -maxdepth 1 -type d -print -quit)")
tar -C "$work_dir" -czf "$archive" "$package_dir"
if command -v shasum >/dev/null 2>&1; then
  shasum -a 256 "$archive" >"$archive.sha256"
else
  sha256sum "$archive" >"$archive.sha256"
fi
printf 'signed %s\n' "$archive"
