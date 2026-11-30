# Server setup with the TUI

[← README](../README.md) · [Client setup guide →](CLIENT-SETUP.md)

For client connectivity through Ubiquiti infrastructure, see [UniFi Teleport VPN setup](UNIFI-TELEPORT-SETUP.md). Teleport carries SSH only; model ports remain loopback-only.

Use server mode on the host that will run Ollama and llama.cpp. It supports macOS, Linux, and Windows. Apple Silicon macOS can additionally use native Metal acceleration.

## Supported server combinations

```mermaid
flowchart TB
    Clients["Clients<br/>macOS / Linux / Windows"]
    Direct["Direct LAN"]
    WG["WireGuard"]
    TP["UniFi Teleport"]

    subgraph macOS["macOS server"]
        MSSH["OpenSSH"]
        Metal["Metal / native acceleration"]
        MOllama["Ollama<br/>127.0.0.1:11434"]
        MLlama["llama.cpp<br/>127.0.0.1:9931"]
        MOllama --> Metal
        MLlama --> Metal
    end

    subgraph Linux["Linux server"]
        LSSH["OpenSSH"]
        LOllama["Ollama<br/>127.0.0.1:11434"]
        LLlama["llama.cpp<br/>127.0.0.1:9931"]
    end

    subgraph Windows["Windows server"]
        WSSH["OpenSSH"]
        WOllama["Ollama<br/>127.0.0.1:11434"]
        WLlama["llama.cpp<br/>127.0.0.1:9931"]
    end

    Clients --> Direct
    Clients --> WG
    Clients --> TP
    Direct --> MSSH
    Direct --> LSSH
    Direct --> WSSH
    WG --> MSSH
    WG --> LSSH
    WG --> WSSH
    TP --> MSSH
    TP --> LSSH
    TP --> WSSH
    MSSH --> MOllama
    MSSH --> MLlama
    LSSH --> LOllama
    LSSH --> LLlama
    WSSH --> WOllama
    WSSH --> WLlama
```

Any client OS can use any server OS above. The server OS determines service persistence and acceleration choices; the client OS determines local SSH identity/tooling. The only invalid combination is exposing model ports directly over LAN/VPN:

```mermaid
flowchart LR
    C["Client"]
    WAN["LAN / WireGuard / Teleport"]
    APIs["0.0.0.0 ports 11434 / 9931"]
    C -- "DO NOT route model APIs directly" --> WAN
    WAN -.-x APIs
```

Use [Client setup](CLIENT-SETUP.md) for the selected transport and [UniFi Teleport setup](UNIFI-TELEPORT-SETUP.md) when applicable.

## 1. Enable SSH

Enable the server OS's OpenSSH service before client access:

- **macOS:** System Settings → General → Sharing → Remote Login
- **Linux:** install and enable the distribution's `openssh-server`
- **Windows:** install/enable OpenSSH Server, set the service to start as needed, and allow it through the firewall for trusted networks only

Use a dedicated or trusted account. Preserve console access while clients enroll new SSH identities.

## 2. Install engines

The server needs:

- `ollama`
- `llama-server` from llama.cpp
- `curl`
- `lsof` on macOS/Linux

You may install these before launching the wizard, or start the wizard and use its preflight to identify missing tools.

## 3. Start server mode

Run:

```sh
model-server-wizard -role=server
```

The header shows the detected OS, architecture, and role. If needed, press `r` on **Welcome** to switch from client mode.

On **Welcome**:

- Press `p` for the local server preflight.
- On macOS, press `b` to preview missing Homebrew packages and `b` again to approve installation.
- On Linux/Windows, `b` reports packages for the native package manager; install them outside the wizard.
- Resolve missing engine/tool errors, rerun `p`, and press `Enter`.

## 4. Server storage

Enter one absolute native model root. These values are examples and must be changed to the path you actually want:

| OS | Example |
|---|---|
| macOS/Linux | `/srv/ai-models` or `/Users/alex/ai-models` — change the account/folder to the real writable location |
| Windows | `C:\AI Models` or `D:\Models` — change the drive/folder to the real writable location |

Only the model-root input is shown in server mode. Press `Ctrl+S` to save, then `Enter` to validate.

For `/srv/ai-models`, the wizard derives:

```text
Local Ollama:       /srv/ai-models/ollama
Local Hugging Face: /srv/ai-models/huggingface/hub
```

Enter the parent root, not `ollama` or `huggingface/hub` itself. Do not use a relative value such as `models` or a path from the client machine.

## 5. Separate stores

Review the derived paths:

```text
<root>/ollama
<root>/huggingface/hub
```

On Windows these are displayed with native separators.

Press `m` to create both directories. Existing content is preserved; the operation does not merge or delete data.

## 6. Configure native engines

This step is manual. Bind services to loopback only.

### Ollama

Configure:

```text
OLLAMA_HOST=127.0.0.1:11434
OLLAMA_MODELS=<root>/ollama
```

Example for `/srv/ai-models`:

```text
OLLAMA_HOST=127.0.0.1:11434
OLLAMA_MODELS=/srv/ai-models/ollama
```

Start Ollama with those values in the platform shell/service environment.

### llama.cpp

Start `llama-server` with:

- loopback host/bind `127.0.0.1`
- port `9931`
- an existing GGUF model path

Use the display-specific llama.cpp flag names supported by your installed version; the wizard does not invent a model filename.

### Hugging Face layout

If a process reads Hugging Face models, use:

```text
HF_HOME=<root>/huggingface
HF_HUB_CACHE=<root>/huggingface/hub
```

Example for `C:\AI Models`:

```text
HF_HOME=C:\AI Models\huggingface
HF_HUB_CACHE=C:\AI Models\huggingface\hub
```

Never bind either model port to `0.0.0.0`.

## 7. Native engines probe

Press `p` in **Native engines**:

- macOS/Linux: checks `PATH` and uses `lsof` for listener inspection.
- Windows: uses PowerShell `Get-Command` and `Get-NetTCPConnection`.

Expected loopback listeners:

```text
127.0.0.1:11434
127.0.0.1:9931
```

Fix missing commands, bind settings, or service permissions before continuing.

## 8. Verify APIs

Press `v`. The local checks should return successful 2xx responses:

- `http://127.0.0.1:11434/api/tags`
- `http://127.0.0.1:9931/v1/models`

## 9. Make services persistent

After both terminal-started services work:

- **macOS:** create launchd jobs for the exact tested commands/environment.
- **Linux:** create systemd units (or the distribution's service-manager equivalent).
- **Windows:** create Services/Task Scheduler definitions or use a service wrapper approved by your environment.

Restart the service, then repeat **Native engines** and **Verify APIs**.

## 10. Enable the client

Keep server APIs loopback-only. A client will reach them through SSH local forwards, not directly over LAN, WireGuard, or UniFi Teleport.

Continue with the linked [client setup guide](CLIENT-SETUP.md) to:

- verify/accept the server host key
- install a client public key
- migrate model stores
- open loopback SSH tunnels
- verify client-side APIs

## Recovery

- If `m` fails, verify the account can write the selected root.
- If engines are installed but missing from `PATH`, use stable absolute paths or persist the service environment.
- If a probe reports a public bind, stop and reconfigure the service to `127.0.0.1`.
- If a client tunnel fails, verify OpenSSH is running and the loopback model services are healthy before changing client settings.

[← README](../README.md) · [Configure the client next →](CLIENT-SETUP.md)

[UniFi Teleport setup](UNIFI-TELEPORT-SETUP.md)
