# Contributing

Thank you for helping improve Model Server Wizard.

## Before contributing

- Search existing issues and pull requests before opening a duplicate.
- For substantial behavior, transport, security, or release changes, open an issue first so the approach can be discussed.
- Keep changes focused. Do not include unrelated formatting, dependency, or generated-file changes.
- Never include credentials, private keys, certificates, tokens, personal paths, model data, or captured sensitive terminal output.

## Development

The project requires the latest stable Go version listed in `go.mod`.

```sh
go test ./...
go vet ./...
go build ./cmd/model-server-wizard
```

For release packaging:

```sh
./scripts/package.sh
```

When changing release/signing behavior, also validate:

```sh
bash -n scripts/package.sh scripts/sign-macos.sh scripts/sign-archive.sh scripts/build-macos-pkg.sh
```

Use the repository's existing formatting and run `gofmt` on changed Go files.

## Cross-platform changes

Client and server behavior must remain correct on macOS, Linux, and Windows unless a platform exception is explicit and documented.

For OS-sensitive changes:

- Use platform-native paths and process discovery.
- Do not assume `/bin/sh`, `lsof`, Keychain, PowerShell, or Homebrew exists on every host.
- Add focused tests for path validation, command construction, and role behavior.
- Cross-compile or test the affected target where practical.

## Security-sensitive contributions

- Preserve loopback-only model binds and SSH local forwards.
- Do not introduce direct LAN/VPN exposure for ports `11434` or `9931`.
- Avoid shell interpolation when process arguments can be used.
- Validate user-controlled host, path, alias, and account fields.
- Keep VPN tokens, private keys, signing material, and certificate passwords out of source, logs, fixtures, issues, and pull requests.
- Follow the private reporting process in [SECURITY.md](SECURITY.md) for vulnerabilities.

## Documentation

Update directly related documentation when behavior, inputs, commands, transport options, or release requirements change:

- `README.md`
- `docs/CLIENT-SETUP.md`
- `docs/SERVER-SETUP.md`
- `docs/UNIFI-TELEPORT-SETUP.md` for UniFi Teleport changes
- `docs/SIGNING.md` for signing or distribution changes
- `docs/man/man1/model-server-wizard.1` for user-facing command behavior

Use relative links with explicit README backlinks for new setup guides.

## Pull requests

1. Create a focused branch.
2. Implement the change and add tests for introduced behavior.
3. Run formatting, tests, vet, and the smallest relevant cross-platform checks.
4. Update documentation and sample commands.
5. Open a pull request with:
   - the problem being solved
   - the approach and platform impact
   - validation performed
   - security or migration considerations, if any

Do not commit generated `dist/` output, P12/PFX files, GPG private keys, or local configuration.

## License

By contributing, you agree that your contribution is licensed under the repository's [GNU AGPLv3 license](LICENSE).
