# Model Server Wizard

[![License: AGPL v3](https://img.shields.io/badge/License-AGPL_v3-blue.svg)](https://www.gnu.org/licenses/agpl-3.0)

A cross-platform Terminal UI (TUI) tooling for preparing and operating a private, native LLM model servers. Both client and server modes support macOS, Linux, and Windows; Apple Silicon macOS servers additionally support native Metal acceleration. Currently it supports native Ollama and llama.cpp model servers.

The same binary supports two roles:

- **Client mode** handles SSH trust and identity setup, a managed SSH config entry, separate model-store migrations, loopback-only SSH tunnels, and endpoint checks.
- **Server mode** runs locally to create separate model stores, inspect native engine availability and listeners, and verify the loopback APIs without requiring client SSH settings.

Client transport options are direct SSH, WireGuard-over-SSH, and UniFi Teleport-over-SSH. UniFi Teleport is established outside the wizard; the wizard then uses the server address reachable through that VPN for normal SSH and loopback forwards.

On macOS, the wizard can install missing Homebrew packages, including Ollama and llama.cpp, after explicit confirmation. It does **not** configure or start services, install WireGuard, enable the SSH server, or create service definitions; those steps remain platform-specific manual work. Client-to-server orchestration uses the server's existing OpenSSH service rather than a separate wizard daemon or model API.

## Step-by-step TUI guides

- [Client setup](docs/CLIENT-SETUP.md) — SSH trust, identity, model migration, private tunnels, and endpoint verification.
- [Server setup](docs/SERVER-SETUP.md) — platform prerequisites, local stores, native engines, listener checks, and service persistence.
- [UniFi Teleport VPN setup](docs/UNIFI-TELEPORT-SETUP.md) — invite, client connection, routing checks, and TUI transport selection.

The guides link to each other and follow the exact TUI step/key sequence for macOS, Linux, and Windows.

## Build and run

Requires the latest stable Go release (currently 1.27.4). Build from source:

```sh
git clone https://github.com/darkmastermindz/model-server-wizard.git
cd model-server-wizard
go test ./...
go build -o model-server-wizard ./cmd/model-server-wizard
./model-server-wizard
```

## Package locally

The packaging script builds the same macOS, Linux, and Windows archives used by GitHub Actions:

```sh
./scripts/package.sh
VERSION=v1.2.3 GOARCH=amd64 ./scripts/package.sh
VERSION=v1.2.3 GOARCH=arm64 ./scripts/package.sh
VERSION=v1.2.3 GOOS=linux GOARCH=amd64 ./scripts/package.sh
VERSION=v1.2.3 GOOS=windows GOARCH=amd64 ./scripts/package.sh
ls dist/
```

Archives contain the executable, README, man page, AGPLv3/notice files, copied third-party license texts, and a SHA-256 checksum. A cross-compiled archive can be inspected locally, but run the executable on an operating system and architecture matching its target.

Tagged `v*` releases use the separate `Distribution` workflow for native packaging, platform signing, notarization when configured, GitHub provenance attestations, aggregate checksums, and GitHub Release publishing. macOS releases include both:

- `.pkg` installers signed with Developer ID Installer and notarized/stapled for Gatekeeper-friendly installation.
- `.tar.gz` archives containing Developer ID Application-signed binaries and notarized macOS executables for Homebrew/advanced users.

See [Release signing and verification](docs/SIGNING.md) for certificate setup, GitHub secrets, local signing, verification, and key rotation.

## License

Model Server Wizard is licensed under the [GNU Affero General Public License v3.0](LICENSE). The runtime dependency license inventory is compatible with AGPLv3; see [NOTICE](NOTICE) for the principal third-party notices. If you modify and provide this program to users over a network, AGPLv3's source-availability requirements apply.

## Contributing and security

- [Contribution guide](CONTRIBUTING.md)
- [Private security reporting](SECURITY.md)
- Sponsor development with the GitHub **Sponsor** button on the repository.

## Test with Apple Container

Apple Container requires Apple Silicon and macOS 26 or newer. On a supported Mac, install and initialize it with:

```sh
brew install container
container system kernel set --recommended
container system start
./scripts/test-container.sh
```

The test runs the Go test and vet suites in an isolated Linux Go image without touching the host's project files. On unsupported macOS versions, the script exits with an explicit requirement instead of falling back to a different container runtime.

Run `model-server-wizard -role=server` on the model host or `model-server-wizard -role=client` on a client. Omitting `-role` uses the last saved role, defaulting to client mode. The TUI displays the detected OS, architecture, and role; press `r` on the welcome screen to switch roles.

The wizard does not run setup commands while editing fields. Press `p` for the role-specific preflight, `Ctrl+S` to save configuration, and the key shown in each step's help line to perform an operation. On macOS, `b` previews missing Homebrew packages and a second `b` accepts installation; on Linux and Windows, `b` reports the packages to install with the native package manager. Navigate with arrow keys and `Esc`, or click adjacent/completed sidebar steps and use the mouse wheel. Follow the footer for `q`/`Ctrl+C` behavior.

## Manual

An installable section 1 manual is included at `docs/man/man1/model-server-wizard.1`:

```sh
MANPATH="$PWD/docs/man" man model-server-wizard
sudo install -m 0644 docs/man/man1/model-server-wizard.1 /usr/local/share/man/man1/model-server-wizard.1
man model-server-wizard
```

Saving configuration is optional. The file is written to `~/.config/model-server-wizard/config.json` with mode `0600` and contains connection metadata and paths, not private keys or model data.

## Prerequisites

- Client mode: `ssh`, `ssh-keygen`, `ssh-copy-id`, `rsync`, and `curl`. Linux/macOS also use `lsof`; Windows uses PowerShell networking APIs.
- Server mode: `curl`, `ollama`, and `llama-server`; Linux/macOS also use `lsof`.
- A server with OpenSSH Server enabled for a trusted account.
- Existing local model stores if the client will migrate model data to the server.
- For automatic Apple-provider enrollment: macOS Tahoe 26 or newer and `/usr/lib/ssh-keychain.dylib`.

WireGuard is optional and must be configured separately before selecting `wireguard-ssh` in the wizard. Automatic Homebrew installation is available on macOS. On Linux and Windows, install missing tools with the platform package manager; Windows users typically use OpenSSH plus Git for Windows for `ssh`, `ssh-copy-id`, and `rsync`. Apple-specific FIDO enrollment is unavailable there, so create an OpenSSH key manually and enter its path.

## Architecture

```mermaid
flowchart LR
    subgraph Client["Client host"]
        Wizard["Model Server Wizard"]
        SSHClient["Native OpenSSH client"]
        OllamaClient["Ollama client<br/>127.0.0.1:11434"]
        OpenAIClient["llama.cpp client<br/>127.0.0.1:9931"]
        LocalModels["Local model stores<br/>Ollama + Hugging Face"]
        WGClient["Optional WireGuard peer"]
        Wizard --> SSHClient
        Wizard --> LocalModels
        LocalModels -->|resumable rsync over SSH| SSHClient
        OllamaClient --> SSHClient
        OpenAIClient --> SSHClient
        WGClient -. optional private underlay .-> SSHClient
    end

    subgraph Server["Model server host"]
        RemoteLogin["OpenSSH server<br/>macOS / Linux / Windows"]
        FIDO["SSH-specific FIDO identity"]
        Ollama["Native Ollama<br/>127.0.0.1:11434"]
        Llama["Native llama.cpp<br/>127.0.0.1:9931"]
        RemoteOllama["Separate Ollama store"]
        RemoteHF["Separate Hugging Face hub"]
        Ollama --> RemoteOllama
        Llama --> RemoteHF
        RemoteLogin --> Ollama
        RemoteLogin --> Llama
        FIDO -. optional authentication .-> RemoteLogin
    end

    SSHClient -->|"SSH, optionally over WireGuard"| RemoteLogin
    SSHClient -->|"loopback-only -L forwards"| Ollama
    SSHClient -->|"loopback-only -L forwards"| Llama
```

WireGuard is an optional transport underlay for SSH. It does not replace SSH, expose either model API directly, or carry a client bind on a non-loopback interface.

## Intended setup

### Server host

1. Enable the platform's SSH server: macOS Remote Login, Linux OpenSSH Server, or Windows OpenSSH Server. Restrict it to a trusted account.
2. Run `model-server-wizard -role=server`. Press `p` for the local preflight. On macOS, missing packages can be installed through Homebrew; Linux and Windows report the packages to install with the native package manager. Enter an absolute platform-native model root on the next step.
3. Configure Ollama and llama.cpp natively. Bind both servers to `127.0.0.1` and use the separate Ollama and Hugging Face paths displayed by server mode.
4. Use `m` to create the local stores, `p` to inspect engine commands and listeners, and `v` to verify both loopback APIs.
5. Configure persistence with launchd on macOS, systemd on Linux, or Windows Service Manager after the services work in a terminal.

### Client host

1. Run `model-server-wizard -role=client`.
2. On the welcome screen, press `p` to run the platform preflight. On macOS, automatic Secure Enclave/provider enrollment targets macOS Tahoe 26 or newer and checks for Apple’s `/usr/lib/ssh-keychain.dylib`; Linux and Windows use platform OpenSSH identities.
3. Choose direct SSH or WireGuard-over-SSH. For WireGuard, bring up each peer separately, record the server’s peer-network IP in the wizard, and keep each private key only on its own device. The wizard does not collect WireGuard private keys. Inspect the SSH connection and verify the server host key through an independent channel.
4. On macOS, enroll a new SSH-specific `ecdsa-sk` identity with `e` after preflight. On Linux or Windows, create/select an OpenSSH identity with the platform toolchain and set its path.
5. Copy only the public key to the server with `i`, preview and apply the marked SSH config block with `a`, and test key-only authentication with `v`.
6. Confirm Ollama and llama.cpp are installed natively on the server. Keep both servers bound to `127.0.0.1`; set `OLLAMA_HOST=127.0.0.1:11434` and `OLLAMA_MODELS` to the separate Ollama directory. Set `HF_HOME` to the Hugging Face root and `HF_HUB_CACHE` to its `hub` child if a process needs that cache.
7. Preview each `rsync` migration with `o` or `h`, then explicitly confirm it by pressing `O` or `H` twice. Ollama and Hugging Face data go to separate sibling directories. Rerun a copy safely after an interruption.
8. Open the loopback-only SSH tunnels with `t` and verify the endpoints with `v`:
   - `http://127.0.0.1:11434/api/tags`
   - `http://127.0.0.1:9931/v1/models`

The first URL is an Ollama verification endpoint; Ollama-aware clients normally use `http://127.0.0.1:11434` as their base URL. The second is a llama.cpp OpenAI-compatible verification endpoint; clients normally use `http://127.0.0.1:9931/v1` as their base URL. GitHub Copilot can use these endpoints only in a version/configuration that explicitly supports custom or bring-your-own-key model providers.

## Usage sequence

```mermaid
sequenceDiagram
    actor User
    participant TUI as Model Server Wizard
    participant Client as Client host
    participant Mini as Model server
    participant FIDO as Touch ID / Secure Enclave

    User->>TUI: Enter alias, host, user, key, and model paths
    opt Use WireGuard
        User->>Client: Bring up WireGuard peer
        User->>TUI: Enter server peer IP and select WireGuard-over-SSH
    end
    TUI->>Client: Run platform OpenSSH preflight
    TUI->>Mini: SSH host-trust connection
    User->>TUI: Independently verify and accept host fingerprint
    opt macOS Apple provider
        TUI->>FIDO: Request a new SSH-specific ecdsa-sk identity
        FIDO-->>TUI: Produce local key files after user approval
    end
    TUI->>Mini: Install public key
    TUI->>Client: Safely update isolated managed SSH config block
    TUI->>Mini: Create separate Ollama and Hugging Face directories
    TUI->>Mini: Inspect native engines and loopback listeners
    loop For each model store
        TUI->>Mini: Preview resumable rsync
        User->>TUI: Explicitly confirm after reviewing preview
        TUI->>Mini: Copy without --delete
    end
    TUI->>Mini: Start SSH loopback-only port forwards
    TUI->>Client: Probe 127.0.0.1 Ollama and llama.cpp APIs
    TUI-->>User: Show local endpoint configuration
```

At no point does the sequence delete source models, upload a private SSH key, or bind the model APIs to a public interface.

## Trust and security boundaries

- Platform-native or detected OpenSSH binaries, not a replacement SSH implementation, are used for SSH operations. System and supported package-manager paths are recognized.
- WireGuard is an optional private underlay for SSH. The SSH host becomes the server’s WireGuard peer IP, but Ollama and llama.cpp still bind to the server’s `127.0.0.1` and are exposed only through SSH loopback forwards. Do not route model ports directly over WireGuard.
- Provider-based enrollment and initial SSH trust are interactive. The TUI temporarily yields control to the external process and restores the full-screen interface afterward.
- Service ports remain loopback-only on the server and client. The SSH process forwards `127.0.0.1:11434` and `127.0.0.1:9931`; it never listens on `0.0.0.0`.
- `~/.ssh/config` is updated atomically, only between `# BEGIN model-server-wizard managed block` and `# END model-server-wizard managed block`. Existing unmanaged entries remain intact.
- Inputs containing command or newline injection characters are rejected where the wizard validates aliases, hosts, account names, and remote paths. Local path arguments do not pass through a local shell. Remote commands are passed to SSH as quoted shell fragments where a remote shell is unavoidable.
- Migration commands intentionally omit `--delete`. The wizard never removes, overwrites, or rewrites source models except where the normal `rsync` copy semantics update the destination.
- No private key, credential, passkey secret, or model content is stored in this source module. The private SSH identity remains in the client’s SSH directory.

This wizard is not a firewall, SSH server hardening tool, malware scanner, or backup system. Keep the server behind trusted networking, patch both hosts, verify host fingerprints, and retain an independent backup of valuable models.

## Limitations

- Automatic provider checks and enrollment target macOS Tahoe 26 or newer on the client. Older macOS or a missing provider produces a preflight error; enroll an SSH FIDO identity manually using the supported Apple or OpenSSH workflow instead.
- SSH server enablement, hardware/TID token approval, model downloads, engine and service configuration, and platform service persistence remain manual. On macOS, after explicit confirmation, the wizard can install engine packages with Homebrew. It does not guess a model filename or daemon configuration.
- Client/server prerequisites are validated for the active platform. Linux and macOS use `lsof`; Windows uses PowerShell listener inspection. System paths and supported package-manager paths are recognized. Missing macOS prerequisites can be installed through the explicit two-key `b` confirmation.
- Native Metal acceleration requires an Apple Silicon macOS server running Ollama and llama.cpp natively. This setup deliberately does not containerize either engine.
- GitHub Copilot support for custom model endpoints depends on the current product plan and client feature availability; the local endpoints do not grant that capability.

## Recovery

- Cancel an `rsync` transfer with `Ctrl+C`; rerun the same preview/copy step to resume. The partial destination is preserved.
- Interrupting an SSH tunnel stops only that client-side process. Restart the server services or reconnect the tunnel as needed.
- If an identity fails, keep the old SSH password/console access available, enroll another key, and verify the exact `IdentityFile`.
- If a config entry causes trouble, remove only the two marked boundaries and their contained lines. Your unrelated SSH hosts are outside the block.
- If a migration was pointed at the wrong destination, stop and verify each directory. The wizard separates store types but cannot infer model-file semantics from arbitrary paths.
