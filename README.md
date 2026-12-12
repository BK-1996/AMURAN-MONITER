<div align="center">
  <img src="assets/amuran-logo.png" alt="AMURAN Monitor" width="96" />
  <h1>AMURAN Monitor</h1>
  <p><b>Cross-ISP Classroom Monitoring, Endpoint Control &amp; End-to-End Encrypted Administration Suite</b></p>
  <p>Acting Developer: <b>BK</b> · Clean-Room Reimplementation Referenced from <a href="https://github.com/veyon/veyon">Veyon</a></p>
</div>

---

## Overview

**AMURAN Monitor** is an open-source classroom monitoring and computer management platform engineered in **Go** and **HTML5/WebSockets**. It is built as a clean-room recreation that takes architectural, cryptographic, and feature-set references from **[Veyon (Virtual Eye On Networks)](https://github.com/veyon/veyon)** while adding cross-ISP WAN connectivity, zero-trust end-to-end encryption, and simultaneous Dual-Master (Primary + Co-Master) support.

---

## Reference & Attribution to Veyon

AMURAN Monitor directly references the open-source design of **[github.com/veyon/veyon](https://github.com/veyon/veyon)** (Copyright © 2004–2026 Tobias Junghans / Veyon Solutions, licensed under **GPLv2**):

- **4096-Bit RSA PEM Key Compatibility**: Uses standard PKCS#8 / PKIX PEM key files (`<name>_private_key.pem` / `<name>_public_key.pem` and `keys/private/<name>/key`, `keys/public/<name>/key`), allowing direct import and export of real Veyon authentication keys.
- **128-Byte Challenge-Response Model**: Implements Veyon's cryptographic random challenge authentication flow (`128`-byte challenge verified against installed RSA-4096 public keys).
- **Complete Veyon Feature Taxonomy**: Implements all core Veyon feature UIDs (`MonitoringMode`, `RemoteView`, `RemoteControl`, `Demo`, `ScreenLock`, `TextMessage`, `IdentifyUser`, `DistributeFiles`, `FileCollect`, `StartApp`, `OpenWebsite`, `Screenshot`, `PowerOn` Wake-on-LAN, `PowerDown`, `Reboot`, `UserLogoff`).

> AMURAN Monitor is an independent reimplementation developed by **BK** and is not affiliated with or endorsed by Veyon Solutions. See [LICENSE](LICENSE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

---

## Extra Features Added in AMURAN Monitor

| Capability | Original Veyon | AMURAN Monitor |
|---|---|---|
| **Cross-ISP / WAN Monitoring** | Requires LAN or manual VPN setup | Built-in outbound WebSocket Reverse-Tunnel Relay (`amuran-relay`) — works behind CGNAT & home routers without port forwarding, plus optional Tailscale detection |
| **End-to-End Encryption (E2EE)** | Unencrypted VNC stream unless wrapped in VPN/SSH | Ephemeral **ECDH P-256 + AES-256-GCM AEAD** per Master-Agent session with monotonic sequence anti-replay |
| **Dual-Master / Co-Master** | Single-key session model | Simultaneous **Primary Master + Co-Master** monitoring & control with independent RSA keys & E2EE sessions |
| **Zero-CLI Student Onboarding** | Manual key copy + Configurator setup | One-file `.veyonauth` bundle (auto-detected when placed beside `amuran-agent.exe` or picked via native Windows file dialog) |
| **Anti-Trojan Upload Guard** | Unrestricted file transfer | Sanitizes filenames, blocks path traversal, and blocks executable/script uploads (`.exe`, `.bat`, `.ps1`, `.dll`, `.msi`, etc.) |
| **Brute-Force Protection** | Basic rejection | Fail-closed startup + automatic 60-second lockout after 3 failed RSA auth attempts |
| **Web Master Console** | Qt desktop GUI | Browser-based Master & Configurator dashboard with live thumbnails, room filters, and Security Audit panel |
| **Single-File Installer & Uninstaller** | MSI/NSIS | Self-extracting `AMURAN-Monitor-Setup.exe` + Windows Apps & Features registered `amuran-uninstall.exe` |

---

## Quick Installation (End Users)

1. Download **`AMURAN-Monitor-Setup.exe`** from [Releases](releases/AMURAN-Monitor-Setup.exe) (or build from source below).
2. Run `AMURAN-Monitor-Setup.exe` to install into `%LOCALAPPDATA%\AMURAN Monitor` with Desktop & Start Menu shortcuts.
3. Double-click **AMURAN Monitor** on your Desktop (opens `http://127.0.0.1:8080`).
4. Follow **[docs/AMURAN-Monitor-Guide.txt](docs/AMURAN-Monitor-Guide.txt)** (also placed on your Desktop) to generate/import keys and connect Student PCs.

---

## Building from Source

Requires **Go 1.21+** (zero external Go module dependencies — builds offline).

```powershell
cd core
go test -v ./...

# Build stripped Windows binaries
go build -ldflags="-s -w" -o ..\dist\bin\amuran-relay.exe .\cmd\amuran-relay
go build -ldflags="-s -w" -o ..\dist\bin\amuran-agent.exe .\cmd\amuran-agent
go build -ldflags="-s -w" -o ..\dist\bin\amuran-master.exe .\cmd\amuran-master
go build -ldflags="-s -w" -o ..\dist\bin\amuran-cli.exe .\cmd\amuran-cli
go build -ldflags="-s -w" -o ..\dist\AMURAN-Monitor.exe .\cmd\amuran-launcher
go build -ldflags="-s -w" -o ..\dist\amuran-uninstall.exe .\cmd\amuran-uninstall
```

---

## Security & Code Signing

See [SECURITY.md](SECURITY.md) for full details on cryptographic authentication, anti-hijack protections, and using [docs/Sign-AMURAN-LocalCert.ps1](docs/Sign-AMURAN-LocalCert.ps1) in managed classroom environments.
