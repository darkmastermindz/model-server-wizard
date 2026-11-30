# Release signing and verification

This repository has two packaging paths:

- `.github/workflows/package.yml` is an unsigned pull-request/manual validation build.
- `.github/workflows/distribution.yml` is the tag/release path for `v*` tags. It builds each platform on a native runner, signs macOS artifacts with protected Developer ID certificates, optionally signs Windows/GPG archives when those signers are configured, creates GitHub provenance attestations, validates the release inventory, and publishes a GitHub Release. Tag runs fail closed when required macOS signing credentials are unavailable; manual `workflow_dispatch` runs remain usable without signer credentials for packaging smoke tests.

Never place a private signing key or certificate in the repository. Store only base64-encoded certificate/key material in protected GitHub Actions environment or repository secrets, restrict tag/release permissions, and rotate compromised credentials immediately.

## Release procedure

1. Update `go.mod` and the README to the intended Go release version.
2. Merge all changes and verify the `Package` workflow is green on macOS, Linux, and Windows.
3. Create an annotated, versioned tag:

   ```sh
   git tag -a v1.2.3 -m "v1.2.3"
   git push origin v1.2.3
   ```

4. Confirm the `Distribution` workflow completed all six package jobs.
5. Check the GitHub Release assets, GitHub provenance attestations, `SHA256SUMS`, and any platform signatures before announcing the release.

Tag naming controls release publication:

- `v1.2.3` creates a stable GitHub Release and marks it as latest.
- `v1.2.3-beta.1` (or another hyphenated prerelease suffix such as `-rc.1`) creates a GitHub prerelease and does not replace the latest stable release.
- `workflow_dispatch` builds and uploads workflow artifacts only; it never creates a GitHub Release.

For a beta:

```sh
git tag -a v1.2.3-beta.1 -m "v1.2.3-beta.1"
git push origin v1.2.3-beta.1
```

The same signed `.tar.gz`, notarized macOS `.pkg`, checksums, signatures, and provenance artifacts are published for stable and beta releases.

Only protected release maintainers should be allowed to push `v*` tags. For stronger control, put the signing secrets in a GitHub environment with required reviewers and configure branch/tag protection for release tags.

The workflow sanitizes the version before it enters archive names, cancels superseded runs for the same ref, applies job timeouts, and retains uploaded workflow artifacts for 14 days. The prepare job receives signer values only to derive boolean availability outputs; package jobs then expose private values only to the target-specific steps that consume them.

## macOS: eliminate the unidentified-developer popup

The message in the screenshot is Gatekeeper rejecting an unsigned or unnotarized executable. Ad-hoc signing (`codesign -s -`), `xattr -d com.apple.quarantine`, Control-clicking, and users choosing **Open Anyway** are not distribution fixes: they bypass checks locally and do not establish a known publisher.

For an open-source project, use an Apple Developer Program account and a standard **Developer ID Application** certificate. Apple does not provide a separate free/open-source notarization identity, and a normal `Apple Development` certificate is insufficient for public distribution.

For a Gatekeeper-friendly macOS installer, also request a **Developer ID Installer** certificate. It uses a separate CSR/private key from the Application certificate and signs the `.pkg`, while the Application certificate signs the CLI inside the installer and inside `.tar.gz` releases.

### First-time macOS setup

1. Enroll the maintainer or sponsoring organization in the Apple Developer Program. The publisher shown by Gatekeeper will be the legal name on this account.
2. On a Mac, open **Xcode → Settings → Accounts**, sign in with the Apple ID, and create/download a **Developer ID Application** certificate. Keep its private key in Keychain Access.
3. In **App Store Connect → Users and Access → Integrations** (or the equivalent developer credential page), create an app-specific password for notarization.
4. Verify the signing identity:

   ```sh
   security find-identity -v -p codesigning
   ```

   Keep the full output value such as `Developer ID Application: Example Inc (TEAMID1234)`.
5. Build without changing the binary afterward. Release archives must contain the exact signed/notarized hash; modifying a binary invalidates its signature.
6. Sign with hardened runtime and a secure timestamp:

   ```sh
   codesign --force --timestamp --options runtime \
     --sign "Developer ID Application: Example Inc (TEAMID1234)" \
     model-server-wizard
   codesign --verify --deep --strict --verbose=2 model-server-wizard
   ```

7. Submit a ZIP containing that exact binary to Apple's notarization service:

   ```sh
   ditto -c -k --sequesterRsrc --keepParent \
     model-server-wizard model-server-wizard.zip
   xcrun notarytool submit model-server-wizard.zip \
     --apple-id maintainer@example.com \
     --team-id TEAMID1234 \
     --password APP_SPECIFIC_PASSWORD \
     --wait
   ```

8. Wait for `Accepted`. If rejected, retrieve the notarization log:

   ```sh
   xcrun notarytool log SUBMISSION_ID \
     --apple-id maintainer@example.com \
     --team-id TEAMID1234 \
     --password APP_SPECIFIC_PASSWORD
   ```

9. Repackage/distribute the exact executable submitted to Apple. Do not rebuild or edit it afterward. Standalone command-line binaries generally cannot be stapled like an `.app`, `.pkg`, or `.dmg`, so rely on Gatekeeper's online notarization lookup.
10. Test on a second Mac that does not already trust the publisher. Download through GitHub/Safari (so quarantine is present), then run:

   ```sh
   spctl --assess --verbose=4 --type execute ./model-server-wizard
   ./model-server-wizard -help
   ```

For releases in this repository, the distribution workflow performs steps 6-8 using protected secrets and the `scripts/sign-macos.sh` script. The resulting tar archive contains the signed executable that was submitted. For the recommended installation experience, `scripts/build-macos-pkg.sh` also creates, signs, notarizes, and staples a `.pkg` with the Developer ID Installer identity.

## macOS certificate configuration

Obtain an Apple **Developer ID Application** certificate from an Apple Developer organization account. Export the certificate and private key from Keychain Access as a password-protected PKCS#12 (`.p12`). Create an app-specific password for notarization and record the Apple ID and Team ID.

Configure these GitHub secrets:

| Secret | Value |
|---|---|
| `MACOS_CERTIFICATE_P12` | Base64 of the `.p12`, on one line |
| `MACOS_CERTIFICATE_PASSWORD` | Password used to encrypt the `.p12` |
| `MACOS_SIGNING_IDENTITY` | Full common name, for example `Developer ID Application: Example Inc (TEAMID1234)` |
| `MACOS_INSTALLER_CERTIFICATE_P12` | Base64 of a separate Developer ID Installer `.p12` |
| `MACOS_INSTALLER_CERTIFICATE_PASSWORD` | Password used to encrypt the installer `.p12` |
| `MACOS_INSTALLER_SIGNING_IDENTITY` | Full name, for example `Developer ID Installer: Example Inc (TEAMID1234)` |
| `APPLE_ID` | Apple Developer account email |
| `APPLE_TEAM_ID` | Ten-character Apple Team ID |
| `APPLE_APP_PASSWORD` | App-specific password for notarization |

Encode the certificate:

```sh
base64 < signing.p12 | tr -d '\n'
```

The release workflow creates a temporary keychain, imports the identity, signs the arm64 and amd64 binaries with hardened runtime and a trusted timestamp, verifies each signature, and submits each binary ZIP to Apple notarization when all three notarization values are present. The keychain is deleted even if signing fails.

For the recommended Gatekeeper-friendly distribution, the workflow separately imports a Developer ID Installer identity, creates a product package that installs the CLI at `/usr/local/bin/model-server-wizard` and the manual page at `/usr/local/share/man/man1`, signs the `.pkg`, submits it to notarization, and staples the accepted ticket. The same release still includes the `.tar.gz` archive containing the Developer ID Application-signed executable.

To configure the Installer identity:

1. In Apple Developer → Certificates, create **Developer ID Installer** using a new CSR/private key.
2. Install the downloaded certificate into the login keychain where its new private key already exists.
3. Export that identity as a password-protected `.p12`.
4. Set the three `MACOS_INSTALLER_*` GitHub secrets listed above.

To sign locally:

```sh
export MACOS_SIGNING_IDENTITY='Developer ID Application: Example Inc (TEAMID1234)'
export APPLE_ID='maintainer@example.com'
export APPLE_TEAM_ID='TEAMID1234'
export APPLE_APP_PASSWORD='app-specific-password'
./scripts/package.sh
./scripts/sign-macos.sh dist/model-server-wizard_dev_darwin_arm64.tar.gz
```

Verify an extracted binary:

```sh
codesign --verify --deep --strict --verbose=2 model-server-wizard
spctl -a -vv --type execute model-server-wizard
```

A standalone Go CLI is not an `.app`, `.pkg`, or `.dmg`; Apple notarization authenticates the submitted signed executable but `stapler` cannot attach a ticket to the raw executable. Use the signed/notarized/stapled `.pkg` for end users. The `.tar.gz` remains useful for automation/Homebrew-style distribution and contains a Developer ID Application-signed executable, but extracting and double-clicking a raw CLI can still trigger a Gatekeeper prompt.

## Windows: Authenticode

Use an organization-issued **Code Signing** certificate in PKCS#12 form. Modern public releases should use a hardware-backed or cloud signing arrangement supported by the certificate authority, when available. The current workflow accepts an ordinary PFX because it is directly consumable by `signtool`.

Configure:

| Secret | Value |
|---|---|
| `WINDOWS_CERTIFICATE_PFX` | Base64 of the code-signing `.pfx` |
| `WINDOWS_CERTIFICATE_PASSWORD` | Password used to encrypt the PFX |

Encode with PowerShell:

```powershell
[Convert]::ToBase64String([IO.File]::ReadAllBytes("signing.pfx"))
```

The workflow signs each `.exe` with SHA-256, uses DigiCert's RFC 3161 timestamp service, and verifies the Authenticode signature with Windows SDK `signtool`.

To sign locally, run from PowerShell with the Windows SDK installed:

```powershell
./scripts/sign-windows.ps1 `
  dist/model-server-wizard_dev_windows_amd64.tar.gz `
  C:\secure\signing.pfx `
  $env:WINDOWS_CERTIFICATE_PASSWORD
```

Verify the extracted executable:

```powershell
signtool verify /pa /v model-server-wizard.exe
```

Windows SmartScreen reputation is separate from a valid Authenticode signature. A newly issued certificate may still show a reputation prompt until the publisher and binary establish reputation.

## Archive signatures: GPG

Create a dedicated release signing key, protect its private half with a passphrase, and publish only the public key and fingerprint. Configure:

| Secret | Value |
|---|---|
| `LINUX_GPG_PRIVATE_KEY` | Base64 of an ASCII-armored secret key export |
| `LINUX_GPG_FINGERPRINT` | Full 40-character fingerprint |
| `LINUX_GPG_PASSPHRASE` | Secret key passphrase, or empty if an unprotected signing subkey is intentionally used |

Export and encode the secret key locally:

```sh
gpg --armor --export-secret-keys FINGERPRINT > release-key.asc
base64 < release-key.asc | tr -d '\n'
gpg --armor --export FINGERPRINT > model-server-wizard-release.pub
```

When `LINUX_GPG_*` secrets are configured, the release workflow signs every platform `.tar.gz` archive and its `.sha256`, including macOS and Windows archives. It also signs the combined `SHA256SUMS` manifest. This complements macOS/Windows native publisher signatures; the GPG signature authenticates the archive bytes themselves.

Verify:

```sh
gpg --import model-server-wizard-release.pub
gpg --verify SHA256SUMS.asc SHA256SUMS
sha256sum -c SHA256SUMS
```

## GitHub provenance

Each distribution package and checksum is submitted to GitHub's artifact attestation service with `actions/attest@v4`. Verify an archive with GitHub CLI:

```sh
gh attestation verify \
  model-server-wizard_v1.2.3_linux_amd64.tar.gz \
  --repo darkmastermindz/model-server-wizard
```

Attestation proves which workflow produced the subject digest. It does not replace platform publisher signatures.

## Secret handling and rotation

- Use a protected GitHub `release` environment and require reviewer approval for tag-triggered distribution runs.
- Grant the workflow only `contents: read` until the final release job, which needs `contents: write`; signing jobs additionally receive only attestation/OIDC permissions.
- Set certificate/key expiry calendar reminders and verify timestamped releases remain valid after expiry.
- Rotate the credential immediately if a key, PFX password, Apple app-specific password, or secret key is exposed.
- For certificate renewal, publish the new public certificate/fingerprint and keep the previous public key available so older releases remain verifiable.
- Never log a private key, PFX password, app-specific password, or full signing secret.
