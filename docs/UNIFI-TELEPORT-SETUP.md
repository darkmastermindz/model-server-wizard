# UniFi Teleport VPN setup

[← README](../README.md) · [Client setup](CLIENT-SETUP.md) · [Server setup](SERVER-SETUP.md)

UniFi Teleport is an optional VPN underlay for SSH. The wizard does not create invitations, import WireGuard credentials, or manage a UniFi console. Configure Teleport in UniFi first, then select `unifi-teleport-ssh` in client mode.

## What Teleport changes

```text
Client -> UniFi Teleport VPN -> server LAN address -> OpenSSH
                                                  -> 127.0.0.1:11434 (SSH forward)
                                                  -> 127.0.0.1:9931  (SSH forward)
```

Teleport carries SSH connectivity. It must not be used to expose the Ollama or llama.cpp ports directly.

## Supported Teleport combinations

```mermaid
flowchart LR
    subgraph Clients["Clients"]
        Mac["macOS"]
        Linux["Linux"]
        Windows["Windows"]
    end

    Invite["UniFi Teleport invitation"]
    Console["UniFi Console / gateway"]
    VPN["Teleport VPN route"]

    subgraph Servers["Model servers"]
        SMac["macOS<br/>OpenSSH"]
        SLinux["Linux<br/>OpenSSH"]
        SWindows["Windows<br/>OpenSSH"]
    end

    Loop["Client loopback<br/>127.0.0.1:11434<br/>127.0.0.1:9931"]
    Service["Server loopback<br/>127.0.0.1:11434<br/>127.0.0.1:9931"]

    Mac --> Invite
    Linux --> Invite
    Windows --> Invite
    Invite --> Console --> VPN
    VPN --> SMac
    VPN --> SLinux
    VPN --> SWindows
    SMac -->|"SSH -L"| Loop
    SLinux -->|"SSH -L"| Loop
    SWindows -->|"SSH -L"| Loop
    SMac --> Service
    SLinux --> Service
    SWindows --> Service
```

This is one transport option among the [client setup combinations](CLIENT-SETUP.md#supported-topology-combinations). See [Server setup](SERVER-SETUP.md#supported-server-combinations) for platform-specific service behavior.

## 1. Prepare the UniFi gateway

In UniFi Network:

1. Open the UniFi Console that controls the server's local network.
2. Confirm the model server has a stable LAN address, preferably a DHCP reservation.
3. Verify the server's OpenSSH port is allowed from trusted VPN/Teleport clients.
4. Do not publish ports `11434` or `9931` to the WAN or Teleport network.

Example:

```text
Server LAN address: 192.168.1.50
SSH port:           22/tcp
Ollama:             127.0.0.1:11434 only
llama.cpp:          127.0.0.1:9931 only
```

Replace every value with the actual server/network values.

## 2. Create a Teleport invitation

In the UniFi console:

1. Open the **Teleport & VPN** area.
2. Create a Teleport invitation/configuration for the intended user and device.
3. Limit access to the required server/network where UniFi supports a scoped policy.
4. Send the invitation through a trusted channel and revoke it when the device no longer needs access.

Do not paste the invitation, token, private key, or full VPN configuration into the wizard or a GitHub issue.

## 3. Connect the client

Install/open the official UniFi client supported for the client's operating system and activate the Teleport invitation.

Confirm the VPN is connected, then find the server:

```sh
# macOS/Linux
ping 192.168.1.50
ssh alex@192.168.1.50

# PowerShell
Test-NetConnection 192.168.1.50 -Port 22
ssh alex@192.168.1.50
```

Replace `192.168.1.50` and `alex` with the server's actual values. Stop if port 22 is not reachable; fix UniFi routing/firewall policy before continuing with the wizard.

## 4. Enter values in client mode

Start:

```sh
model-server-wizard -role=client
```

In **Client + server**, enter:

| TUI field | Teleport example | Command/check |
|---|---|---|
| Server host / IP | `studio-server.local` or original LAN IP | Direct-SSH fallback; not used while Teleport transport is selected |
| UniFi Teleport host / IP | `192.168.1.50` | `ping 192.168.1.50` and `ssh alex@192.168.1.50` must succeed |
| Server username | `alex` | On the server: `whoami` (or `$env:USERNAME` on Windows) |
| SSH private key path | `~/.ssh/id_ed25519` | `ssh-keygen -y -f ~/.ssh/id_ed25519 >/dev/null` |

Do not enter the UniFi invitation ID, VPN tunnel IP, or private key unless it is also the server address the SSH client can actually route to.

## 5. Select Teleport in the TUI

1. Press `w` until the route step displays `unifi-teleport-ssh`.
2. Confirm **SSH destination** matches the Teleport host/IP from the table above.
3. Press `c` and verify the SSH host fingerprint independently.
4. Continue through SSH identity/configuration steps as described in [Client setup](CLIENT-SETUP.md).
5. Press `t` to open only the SSH loopback forwards.

The resulting SSH host block points to the Teleport-reachable server address. The model APIs remain bound to `127.0.0.1` on the server and client.

## 6. Verify security boundaries

After setup:

```sh
ssh studio-server 'netstat -an | grep -E "11434|9931"'
```

On macOS/Linux, prefer the server's `lsof` output:

```sh
ssh studio-server 'lsof -nP -iTCP:11434 -iTCP:9931 -sTCP:LISTEN'
```

On Windows:

```powershell
Get-NetTCPConnection -State Listen -LocalPort 11434,9931
```

Expected local addresses begin with `127.0.0.1`; reject `0.0.0.0`, `[::]`, or a LAN/WAN address.

## Troubleshooting

- **Port 22 unreachable:** fix Teleport routing/firewall policy; do not expose it publicly as a workaround.
- **SSH works but client APIs fail:** verify both services are running on the server and bound to loopback.
- **Teleport disconnects:** reconnect VPN, then restart the foreground SSH tunnel with `t`.
- **Wrong address after changing networks:** update the **UniFi Teleport host / IP** field and reapply the managed SSH config.
- **No DNS through Teleport:** use the server's stable LAN IP instead of its hostname.

[← Client setup](CLIENT-SETUP.md) · [Server setup](SERVER-SETUP.md) · [README](../README.md)
