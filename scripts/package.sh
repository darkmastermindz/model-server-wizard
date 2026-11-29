#!/usr/bin/env bash

set -euo pipefail

version="${VERSION:-${1:-dev}}"
if [[ ! "$version" =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ ]]; then
  printf 'invalid version for package name: %s\n' "$version" >&2
  exit 2
fi
goos="${GOOS:-darwin}"
goarch="${GOARCH:-$(go env GOARCH)}"
output_dir="${OUTPUT_DIR:-dist}"
package_name="model-server-wizard_${version}_${goos}_${goarch}"
package_dir="$output_dir/$package_name"

case "$goos/$goarch" in
  darwin/amd64|darwin/arm64) ;;
  *)
    printf 'unsupported packaging target: %s/%s\n' "$goos" "$goarch" >&2
    exit 2
    ;;
esac

rm -rf "$package_dir"
mkdir -p "$package_dir/bin" "$package_dir/share/man/man1"

CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
  go build -trimpath -ldflags="-s -w -buildid=" \
  -o "$package_dir/bin/model-server-wizard" \
  ./cmd/model-server-wizard
install -m 0644 README.md "$package_dir/README.md"
install -m 0644 docs/man/man1/model-server-wizard.1 \
  "$package_dir/share/man/man1/model-server-wizard.1"

tar -C "$output_dir" -czf "$output_dir/$package_name.tar.gz" "$package_name"
shasum -a 256 "$output_dir/$package_name.tar.gz" >"$output_dir/$package_name.tar.gz.sha256"
rm -rf "$package_dir"

printf '%s\n' "$output_dir/$package_name.tar.gz"
