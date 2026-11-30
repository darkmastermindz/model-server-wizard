#!/usr/bin/env bash

set -euo pipefail

archive=${1:?usage: scripts/sign-linux.sh ARCHIVE}
: "${GPG_KEY_FINGERPRINT:?set GPG_KEY_FINGERPRINT}"

gpg_args=(--batch --yes --armor --pinentry-mode loopback --local-user "$GPG_KEY_FINGERPRINT")
if [[ -n "${GPG_PASSPHRASE:-}" ]]; then
  gpg_args+=(--passphrase "$GPG_PASSPHRASE")
fi

gpg "${gpg_args[@]}" \
  --output "$archive.asc" --detach-sign "$archive"
gpg "${gpg_args[@]}" \
  --output "$archive.sha256.asc" --detach-sign "$archive.sha256"
gpg --verify "$archive.asc" "$archive"
gpg --verify "$archive.sha256.asc" "$archive.sha256"
printf 'signed %s and its checksum\n' "$archive"
