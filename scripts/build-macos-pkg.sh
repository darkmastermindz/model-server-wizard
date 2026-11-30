#!/usr/bin/env bash

set -euo pipefail

archive=${1:?usage: scripts/build-macos-pkg.sh ARCHIVE}
version=${2:?usage: scripts/build-macos-pkg.sh ARCHIVE VERSION}
: "${MACOS_INSTALLER_SIGNING_IDENTITY:?set MACOS_INSTALLER_SIGNING_IDENTITY}"

work_dir=$(mktemp -d)
trap 'rm -rf "$work_dir"' EXIT
tar -xzf "$archive" -C "$work_dir"
package_dir=$(find "$work_dir" -mindepth 1 -maxdepth 1 -type d -print -quit)
binary="$package_dir/bin/model-server-wizard"
if [[ ! -x "$binary" ]]; then
  printf 'signed model-server-wizard binary not found in %s\n' "$archive" >&2
  exit 1
fi
codesign --verify --deep --strict "$binary"

pkg_version=${version#v}
if [[ ! "$pkg_version" =~ ^[0-9]+\.[0-9]+(\.[0-9]+)?([.-][A-Za-z0-9]+)*$ ]]; then
  pkg_version=0.0.0
fi

payload="$work_dir/payload"
mkdir -p "$payload/usr/local/bin" "$payload/usr/local/share/man/man1"
install -m 0755 "$binary" "$payload/usr/local/bin/model-server-wizard"
install -m 0644 "$package_dir/share/man/man1/model-server-wizard.1" \
  "$payload/usr/local/share/man/man1/model-server-wizard.1"

arch=$(basename "$package_dir" | sed -n 's/.*_darwin_//p')
pkg="dist/model-server-wizard_${version}_darwin_${arch}.pkg"
pkgbuild \
  --root "$payload" \
  --identifier io.github.darkmastermindz.model-server-wizard \
  --version "$pkg_version" \
  --install-location / \
  --ownership recommended \
  "$work_dir/component.pkg"

productbuild \
  --package "$work_dir/component.pkg" \
  --sign "$MACOS_INSTALLER_SIGNING_IDENTITY" \
  "$pkg"
pkgutil --check-signature "$pkg"

if [[ -n "${APPLE_ID:-}" && -n "${APPLE_TEAM_ID:-}" && -n "${APPLE_APP_PASSWORD:-}" ]]; then
  xcrun notarytool submit "$pkg" \
    --apple-id "$APPLE_ID" \
    --team-id "$APPLE_TEAM_ID" \
    --password "$APPLE_APP_PASSWORD" \
    --wait
  xcrun stapler staple "$pkg"
  xcrun stapler validate "$pkg"
fi

if command -v shasum >/dev/null 2>&1; then
  shasum -a 256 "$pkg" >"$pkg.sha256"
else
  sha256sum "$pkg" >"$pkg.sha256"
fi
printf '%s\n' "$pkg"
