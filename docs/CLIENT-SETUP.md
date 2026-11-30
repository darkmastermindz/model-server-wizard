# Client setup with the TUI

[← README](../README.md) · [Server setup guide →](SERVER-SETUP.md)

Using UniFi Teleport? Follow the [Teleport VPN setup](UNIFI-TELEPORT-SETUP.md) before selecting `unifi-teleport-ssh`.

Use client mode on the computer that will own SSH credentials, hold optional local model stores, and open private tunnels to the server.

## Supported topology combinations

| Client OS | Server OS | Direct SSH | WireGuard → SSH | UniFi Teleport → SSH |
|---|---|:---:|:---:|:---:|
| macOS | macOS | ✓ | ✓ | ✓ |
| macOS | Linux | ✓ | ✓ | ✓ |
| macOS | Windows | ✓ | ✓ | ✓ |
| Linux | macOS | ✓ | ✓ | ✓ |
| Linux | Linux | ✓ | ✓ | ✓ |
| Linux | Windows | ✓ | ✓ | ✓ |
| Windows | macOS | ✓ | ✓ | ✓ |
| Windows | Linux | ✓ | ✓ | ✓ |
| Windows | Windows | ✓ | ✓ | ✓ |

Apple FIDO/Secure Enclave enrollment is the only macOS-client-specific transport step. The SSH/tunnel topology is available for every client/server pairing above.

```mermaid
flowchart LR
    Client["Client<br/>macOS / Linux / Windows"]

    subgraph Transport["Choose exactly one SSH path"]
        Direct["Direct LAN"]
        WG["WireGuard peer network"]
        TP["UniFi Teleport VPN"]
    end

    SSH["OpenSSH<br/>port 22"]
    Server["Server<br/>macOS / Linux / Windows"]
    Ollama["Ollama<br/>127.0.0.1:11434"]
    Llama["llama.cpp<br/>127.0.0.1:9931"]
    CApps["Local client apps<br/>127.0.0.1 only"]

    Client --> Direct --> SSH
    Client --> WG --> SSH
    Client --> TP --> SSH
    SSH --> Server
    SSH -->|"SSH -L forwards"| Ollama
    SSH -->|"SSH -L forwards"| Llama
    Ollama --> CApps
    Llama --> CApps
```

See [server setup](SERVER-SETUP.md) for service-side combinations and [UniFi Teleport setup](UNIFI-TELEPORT-SETUP.md) for that transport.

## 1. Prepare the server

Before starting client mode:

- Enable OpenSSH Server on the model host:
  - macOS: **System Settings → General → Sharing → Remote Login**
  - Linux: install/enable the distribution's OpenSSH Server package
  - Windows: enable **OpenSSH Server** in Windows optional features or capabilities
- Restrict SSH access to a trusted server account.
- Install and start Ollama and llama.cpp on the server, or complete [server setup](SERVER-SETUP.md) first.
- Confirm both services bind to `127.0.0.1`: Ollama on `11434`, llama.cpp on `9931`.

Keep console or password access available until the new key-only SSH path works.

## 2. Start client mode

Run:

```sh
model-server-wizard -role=client
```

The header shows the detected operating system, architecture, and role. If the binary starts in another role, press `r` on **Welcome**.

On this screen:

- Press `p` for the OpenSSH/client preflight.
- Press `b` to preview missing tools. On macOS, press `b` a second time to approve Homebrew installation. On Linux or Windows, install the listed tools with the native package manager.
- Press `Enter` to continue.

## 3. Client + server

Enter and check each field. Treat these as examples, not deployment defaults:

| Field | What to enter | Command to find or verify the value |
|---|---|---|
| SSH alias | Example `studio-server`. **Change it** unless this is intentionally the local alias. | macOS/Linux: `ssh -G studio-server \| sed -n 's/^hostname /hostname /p'` (replace `studio-server` to inspect an existing alias). If blank, choose the new alias yourself. |
| Server host / IP | Example `studio-server.local` or `192.168.1.50`. **Change it** to the server's actual direct-SSH hostname/IP. | On the server, macOS/Linux: `hostname`; or `ip addr` / `ifconfig`. Windows: `hostname` and `Get-NetIPAddress`. From the client, verify DNS or reachability with `ping <host>` and `ssh <user>@<host>`. |
| Server WireGuard IP | Example `10.44.0.2`. Leave empty for direct SSH; for WireGuard-over-SSH, **change it** to the actual server peer IP. | Run `wg show` on the WireGuard server, or inspect the server peer's `Address = ...` value in its WireGuard configuration. `hostname -I`/`ip addr` on Linux or `Get-NetIPAddress` on Windows can confirm the assigned interface address. |
| UniFi Teleport host / IP | Example `192.168.1.50` or `studio-server.local`. Leave empty unless UniFi Teleport is selected; **change it** to the server address reachable after Teleport connects. | Connect Teleport first, then use the UniFi client/device details to find the server's LAN address. Confirm with `ping <host>` and `ssh <user>@<host>`. Do not enter a Teleport invite/token. |
| Server username | Example `alex`. **Change it** to the exact SSH account; capitalization may matter. | macOS/Linux server: `whoami`; Windows server: `$env:USERNAME` or `whoami`. Use this result while connected to the account that owns the model services. |
| Remote model root | Examples `/srv/ai-models` (Linux), `/Users/alex/ai-models` (macOS), or `C:\AI\Models` (Windows). **Change it** to an absolute writable server path. | macOS/Linux: `printf '%s\n' "$HOME"; mkdir -p /chosen/root && test -w /chosen/root`. Windows: `mkdir C:\chosen\root; Test-Path C:\chosen\root -PathType Container`. Replace `/chosen/root`/`C:\chosen\root` with the proposed root. |
| SSH private key path | Example `~/.ssh/id_ecdsa_sk_studio-server`. **Change it** for your identity name/location. Use the private file, not `.pub`; Windows example `C:\Users\alex\.ssh\id_ed25519`. | macOS/Linux: `ls -la ~/.ssh` then `ssh-keygen -y -f ~/.ssh/<private-key> >/dev/null`. Windows PowerShell: `Get-ChildItem $HOME\.ssh`; `ssh-keygen.exe -y -f "$HOME\.ssh\<private-key>" > $null`. |
| Local Ollama store | Example `~/.ollama/models`. Keep only if that is the real client store. | macOS/Linux: `printf '%s\n' "${OLLAMA_MODELS:-$HOME/.ollama/models}"`; also `test -d "$HOME/.ollama/models"`. Windows: `$env:OLLAMA_MODELS`; if unset, inspect `$HOME\.ollama\models`. |
| Local Hugging Face cache | Example `~/.cache/huggingface/hub`. Keep only if that is the real client cache. | macOS/Linux: `printf '%s\n' "${HF_HUB_CACHE:-${HF_HOME:-$HOME/.cache/huggingface}/hub}"`. Windows PowerShell: `if ($env:HF_HUB_CACHE) { $env:HF_HUB_CACHE } elseif ($env:HF_HOME) { Join-Path $env:HF_HOME hub } else { Join-Path $HOME '.cache\huggingface\hub' }`. |

Before continuing, verify that the direct host and WireGuard IP are not swapped, the username and root path exist on the intended server, and the two local store paths are different directories.

Use `Tab`/`Down` and `Shift+Tab`/`Up` to move through fields. Press `Ctrl+S` to save the configuration. Press `Enter` to validate and continue; `Esc` returns to Welcome.

## 4. Route + Login

- Keep direct SSH unless WireGuard is already configured.
- Press `w` to cycle `direct-ssh`, `wireguard-ssh`, and `unifi-teleport-ssh`.
- For WireGuard-over-SSH, bring up WireGuard separately and enter the server's peer IP first.
- For UniFi Teleport-over-SSH, connect through the UniFi Teleport client first and enter the server's LAN/Teleport-reachable host or IP.
- Press `c` to run the interactive trust connection.
- Verify the server host fingerprint through an independent trusted channel, then accept it.

WireGuard and UniFi Teleport transport SSH only. They do not expose Ollama or llama.cpp directly, and model ports remain SSH loopback forwards.

## 5. SSH identity

On macOS:

1. Run the Welcome preflight and resolve provider errors.
2. Press `e` to request an SSH-specific `ecdsa-sk` identity.
3. Complete Touch ID/user-presence approval.

On Linux or Windows:

1. Automatic Apple Secure Enclave enrollment is unavailable.
2. Create or select a platform OpenSSH identity, for example with `ssh-keygen`.
3. Ensure the private-key path from the configuration step points to that identity.
4. Continue without pressing `e`.

A website passkey in a password manager is not automatically an OpenSSH key.

## 6. Install identity

1. Press `i` to run `ssh-copy-id` and install only the public key on the server.
2. Press `a` to preview the managed block for `~/.ssh/config`.
3. Press `a` again to accept and atomically update only the marked block.
4. Press `v` to test key-only login through the alias.

Do not continue until `v` succeeds. The original console/password access remains the recovery route.

## 7. Separate stores

Press `m` to create sibling remote directories:

```text
<remote-root>/ollama
<remote-root>/huggingface/hub
```

The layouts are deliberately not merged.

## 8. Native engines

Press `p` to inspect the server:

- `ollama` executable
- `llama-server` executable
- listeners on `127.0.0.1:11434` and `127.0.0.1:9931`

If either engine or listener is missing, complete [server setup](SERVER-SETUP.md), then return to this step.

## 9. Copy models

For each store:

1. Press `o` for an Ollama dry-run preview or `h` for a Hugging Face dry-run preview.
2. Read the itemized preview.
3. Press `O` or `H` once to request confirmation.
4. Press the same uppercase key again to start the resumable copy.

Copies omit `--delete`. Source models are preserved. Cancel with `Ctrl+C`, then repeat the same preview/copy step to resume.

## 10. Private tunnels

Press `t` to open:

```text
127.0.0.1:11434 -> server 127.0.0.1:11434
127.0.0.1:9931  -> server 127.0.0.1:9931
```

The SSH process remains foreground. Press `Ctrl+C` in that process to return to the TUI.

## 11. Verify

Press `v`. Both checks should succeed:

- `http://127.0.0.1:11434/api/tags`
- `http://127.0.0.1:9931/v1/models`

Client base URLs are:

- Ollama: `http://127.0.0.1:11434`
- llama.cpp/OpenAI-compatible: `http://127.0.0.1:9931/v1`

Press `q` to finish.

## Recovery

- Navigate backward with `←`, `Esc`, or a completed sidebar step.
- Click adjacent/completed steps, or use the mouse wheel to move between steps.
- If alias login fails, retain the old connection path and verify the exact `IdentityFile`.
- If `~/.ssh/config` is malformed, repair only the marked wizard block.
- If a model copy targets the wrong path, stop and correct the root before copying again.

[← README](../README.md) · [Set up the server first →](SERVER-SETUP.md)

[UniFi Teleport setup](UNIFI-TELEPORT-SETUP.md)
