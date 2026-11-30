# Security policy

## Reporting a vulnerability

Please do **not** report suspected vulnerabilities through a public issue, discussion, pull request, or other public channel.

Use GitHub's private vulnerability reporting for this repository when available:

1. Open the repository's **Security** tab.
2. Choose **Report a vulnerability**.
3. Provide the affected version/commit, platform, impact, and a minimal reproduction.

If private vulnerability reporting is unavailable, open a minimal issue that contains no exploit details and requests a private contact channel. Do not include credentials, private keys, certificate data, model content, or customer/network information.

## What to include

Where possible, provide:

- affected platform(s), architecture, and version/commit
- client or server role and transport: direct SSH, WireGuard, or UniFi Teleport
- exact reproduction steps and expected/actual behavior
- security impact and realistic attack prerequisites
- relevant logs with secrets, tokens, paths, hostnames, and personal data removed
- proposed mitigation, if known

For suspected secret exposure, rotate the credential first if doing so is safe, then report which credential type was affected without sending the secret itself.

## Supported versions

Security fixes target the latest published release and the current `main` branch. The project may provide fixes for a currently supported prerelease when the issue affects release readiness or materially changes the security boundary.

## Security boundaries

Important project boundaries include:

- model APIs stay bound to loopback on server and client
- VPNs carry SSH; they do not expose model ports directly
- private SSH keys and VPN secrets stay on their originating device
- user-controlled command, host, alias, account, and path inputs are validated
- managed SSH configuration changes stay within marked boundaries
- model migration intentionally omits `--delete`
- signing certificates and passwords are held only in protected secret storage

## Response process

Maintainers will acknowledge a private report, assess impact and reproducibility, prepare and test a fix, coordinate a release, and publish an advisory after affected users have had a reasonable remediation path. Timelines depend on severity, exploitability, and platform coordination.

Please avoid public disclosure until the maintainers confirm that a fix is available or agree on a coordinated disclosure date.
