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
  darwin/amd64|darwin/arm64|linux/amd64|linux/arm64|windows/amd64|windows/arm64) ;;
  *)
    printf 'unsupported packaging target: %s/%s\n' "$goos" "$goarch" >&2
    exit 2
    ;;
esac

rm -rf "$package_dir"
mkdir -p "$package_dir/bin" "$package_dir/share/man/man1" \
  "$package_dir/third-party-licenses"

binary_name=model-server-wizard
if [[ "$goos" == windows ]]; then
  binary_name+=.exe
fi

CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
  go build -trimpath -ldflags="-s -w -buildid=" \
  -o "$package_dir/bin/$binary_name" \
  ./cmd/model-server-wizard
install -m 0644 README.md "$package_dir/README.md"
install -m 0644 LICENSE "$package_dir/LICENSE"
install -m 0644 NOTICE "$package_dir/NOTICE"
install -m 0644 docs/man/man1/model-server-wizard.1 \
  "$package_dir/share/man/man1/model-server-wizard.1"

go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}{{"\t"}}{{.Dir}}{{end}}{{end}}' \
  ./cmd/model-server-wizard |
  while IFS=$'\t' read -r module module_dir; do
    [[ -n "$module" && -n "$module_dir" ]] || continue
    while IFS= read -r license; do
      target="${module//\//_}_$(basename "$license")"
      install -m 0644 "$license" "$package_dir/third-party-licenses/$target"
    done < <(find "$module_dir" -maxdepth 1 -type f \
      \( -iname 'LICENSE*' -o -iname 'COPYING*' \) -print)
  done

archive="$output_dir/$package_name.tar.gz"
tar -C "$output_dir" -czf "$archive" "$package_name"
if command -v shasum >/dev/null 2>&1; then
  shasum -a 256 "$archive" >"$archive.sha256"
else
  sha256sum "$archive" >"$archive.sha256"
fi
rm -rf "$package_dir"

printf '%s\n' "$archive"
