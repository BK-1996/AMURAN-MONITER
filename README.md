<div align="center">
  <img src="assets/amuran-logo.png" alt="AMURAN Monitor" width="96" />
  <h1>AMURAN Monitor</h1>
  <p><b>Cross-ISP Classroom Monitoring, Endpoint Control &amp; End-to-End Encrypted Administration Suite</b></p>
  <p>Acting Developer: <b>BK</b> · Clean-Room Reimplementation Referenced from <a href="https://github.com/veyon/veyon">Veyon</a></p>
</div>

---

## Overview

**AMURAN Monitor (v3.1)** is an open-source classroom monitoring and computer management platform engineered in **Go**, native **Windows WPF (.NET)**, and native **Android Java** (`minSdk 26`). It is built as a clean-room recreation that takes architectural, cryptographic, and feature-set references from **[Veyon (Virtual Eye On Networks)](https://github.com/veyon/veyon)** while adding cross-ISP WAN connectivity, zero-trust end-to-end encryption, simultaneous Dual-Master (Primary + Co-Master) support, and a dedicated **Android Master (View-Only)** mobile companion.

---

## Quick Installation (End Users — Download Latest v3.1)

> [!IMPORTANT]
> **Download the latest `v3.1` (`v3.1.2`) installers below rather than older archived builds in `releases/versions/` (`v2.0-stable`, `v2.1`, `v2.2`).** Older versions lack silent background startup fixes, Android uninstall approval alerts, adaptive/manual stream quality switching, and Tailscale jitter fixes.
>
> **Android App Notice:** The Android APK (`AMURAN-Monitor-Android-v3.1.apk`) is **strictly for the Master role** and supports **live screen monitoring (View-Only), Snapshot saving, Stop/Remove Student, and Uninstall Permission approvals for now**. Remote mouse/keyboard control from Android is not included yet (use the Windows PC **Master** app for full remote input control).

### Direct Downloads (Latest `v3.1`)

| Platform | Role &amp; Capabilities | Direct Download (Latest Recommended) | Repository File |
|---|---|---|---|
| **Windows PC** (10 / 11 x64) | Installer lets you pick **Student PC**, **Master PC** (Monitor + Remote Control), or **Both (Dual-Role)** | [**Download AMURAN-Monitor-Setup.exe**](https://github.com/BK-1996/AMURAN-Moniter/raw/main/releases/AMURAN-Monitor-Setup.exe) | [releases/AMURAN-Monitor-Setup.exe](releases/AMURAN-Monitor-Setup.exe) |
| **Android** (8.0+) | **Master Role Only · View-Only Monitor** (live screen viewing, quality selector, landscape mode &amp; live uninstall alerts) | [**Download AMURAN-Monitor-Android-v3.1.apk**](https://github.com/BK-1996/AMURAN-Moniter/raw/main/releases/AMURAN-Monitor-Android-v3.1.apk) | [releases/AMURAN-Monitor-Android-v3.1.apk](releases/AMURAN-Monitor-Android-v3.1.apk) |

Verify SHA-256 hashes anytime against [`releases/versions/v3.1/SHA256SUMS.txt`](releases/versions/v3.1/SHA256SUMS.txt).

### Windows PC Setup Steps
1. Download and run [**AMURAN-Monitor-Setup.exe**](https://github.com/BK-1996/AMURAN-Moniter/raw/main/releases/AMURAN-Monitor-Setup.exe) (delete older Setup files in `Downloads` so you don't accidentally downgrade).
2. Choose your PC's role in the Setup Wizard (**Master PC**, **Student PC**, or **Both**).
3. On a **Master PC**, open **AMURAN Configurator** -> generate a key (password is optional on PC) and save a `.amuranauth` (or `.veyonauth`) onboarding file, or export an `.amuranmaster` bundle for Android.
4. On each **Student PC**, open **AMURAN Student** -> import the `.amuranauth` / `.veyonauth` file once. Future startups and cross-network reconnects happen automatically.
5. Follow **[docs/AMURAN-Monitor-Guide.txt](docs/AMURAN-Monitor-Guide.txt)** (also installed to your Desktop on Master/Both PCs) for full step-by-step instructions.

### Android Master Setup Steps (**Master Role · View-Only**)
1. Download and install [**AMURAN-Monitor-Android-v3.1.apk**](https://github.com/BK-1996/AMURAN-Moniter/raw/main/releases/AMURAN-Monitor-Android-v3.1.apk) on your Android device.
2. Open **Setup & Key**: enter a Classroom Key Name and **Master Password (required on Android)** -> tap **Generate Key** -> tap **Export `.amuranauth`** (or tap **Cross-ISP Relay & Import Options** -> **Import Key** to load an `.amuranmaster` bundle exported from your PC Master).
3. Import that `.amuranauth` file onto your Student PC(s) once.
4. On the **Monitors** tab, tap **Scan** (same Wi-Fi) or enter the Student's Wi-Fi / Tailscale IP in **Setup & Key -> Connect**. Tap any Student card to **Watch** live (with **Auto / High / Med / Low** stream quality and **Landscape** fullscreen), and receive instant push/dialog notifications whenever a Student attempts to uninstall.

---

## Reference & Attribution to Veyon

AMURAN Monitor directly references the open-source design of **[github.com/veyon/veyon](https://github.com/veyon/veyon)** (Copyright © 2004–2026 Tobias Junghans / Veyon Solutions, licensed under **GPLv2**):

- **4096-Bit RSA PEM Key Compatibility**: Uses standard PKCS#8 / PKIX PEM key files (`<name>_private_key.pem` / `<name>_public_key.pem` and `keys/private/<name>/key`, `keys/public/<name>/key`), allowing direct import and export of real Veyon authentication keys.
- **128-Byte Challenge-Response Model**: Implements Veyon's cryptographic random challenge authentication flow (`128`-byte challenge verified against installed RSA-4096 public keys).
- **Complete Veyon Feature Taxonomy**: Implements all core Veyon feature UIDs (`MonitoringMode`, `RemoteView`, `RemoteControl`, `Demo`, `ScreenLock`, `TextMessage`, `IdentifyUser`, `DistributeFiles`, `FileCollect`, `StartApp`, `OpenWebsite`, `Screenshot`, `PowerOn` Wake-on-LAN, `PowerDown`, `Reboot`, `UserLogoff`).

> AMURAN Monitor is an independent reimplementation developed by **BK** and is not affiliated with or endorsed by Veyon Solutions. See [LICENSE](LICENSE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

---

## Extra Features Added in AMURAN Monitor

| Capability | Original Veyon | AMURAN Monitor (`v3.1`) |
|---|---|---|
| **Cross-ISP / WAN Monitoring** | Requires LAN or manual VPN setup | Built-in outbound WebSocket Reverse-Tunnel Relay (`amuran-relay`) + automatic Tailscale `100.64.0.0/10` / Cloudflare permission-gated setup |
| **Android Master Companion** | Desktop only | Dedicated Android APK (`Master` role, View-Only monitoring, landscape pinch-to-zoom, live uninstall Approve/Deny alerts) |
| **Adaptive + Manual Quality** | Fixed framebuffer encoding | Automatic bandwidth adaptation (5-tier WAN/mobile ladder + sliding-window backpressure) plus manual `Auto` / `High` / `Medium` / `Low` selector |
| **End-to-End Encryption (E2EE)** | Unencrypted VNC stream unless wrapped in VPN/SSH | Ephemeral **ECDH P-256 + AES-256-GCM AEAD** per Master-Agent session with monotonic sequence anti-replay |
| **Dual-Master / Co-Master** | Single-key session model | Simultaneous **Primary Master + Co-Master** monitoring & control with independent RSA keys & E2EE sessions |
| **One-File Student Onboarding** | Manual key copy + Configurator setup | Native `.amuranauth` (plus `.veyonauth` compatibility) self-auto-import bundle with optional Master Password (required on Android Master) |
| **Anti-Trojan Upload Guard** | Unrestricted file transfer | Sanitizes filenames, blocks path traversal, and blocks executable/script uploads (`.exe`, `.bat`, `.ps1`, `.dll`, `.msi`, etc.) |
| **Brute-Force Protection** | Basic rejection | Fail-closed startup + automatic 60-second lockout after 3 failed RSA auth attempts |
| **Native Desktop & Protected Uninstaller** | Qt desktop GUI + MSI | Standalone dark WPF apps (`AMURAN Monitor` & `AMURAN Configurator`), Windows Setup Wizard with Role Separation, and Master-permission-guarded `amuran-uninstall.exe` |

---

## Older Versions / Restore Points

We strongly recommend using the latest **v3.1** downloads above. Archived builds remain available for reference in [`VERSIONS.md`](VERSIONS.md) (`releases/versions/`).

---

## Building from Source

Requires **Go 1.21+** (zero external Go module dependencies — builds offline). Android APK builds require **Android SDK + JDK 11+** via [`android/build-apk.ps1`](android/build-apk.ps1).

```powershell
cd core
go test -v ./...

# Build silent GUI Windows binaries (-H=windowsgui)
go build -ldflags="-s -w -H=windowsgui" -o ..\dist\bin\amuran-relay.exe .\cmd\amuran-relay
go build -ldflags="-s -w -H=windowsgui" -o ..\dist\bin\amuran-agent.exe .\cmd\amuran-agent
go build -ldflags="-s -w -H=windowsgui" -o ..\dist\bin\amuran-master.exe .\cmd\amuran-master
go build -ldflags="-s -w -H=windowsgui" -o ..\dist\AMURAN-Monitor.exe .\cmd\amuran-launcher
go build -ldflags="-s -w -H=windowsgui" -o ..\dist\amuran-uninstall.exe .\cmd\amuran-uninstall
go build -ldflags="-s -w -H=windowsgui" -o ..\dist\bin\amuran-configurator.exe .\cmd\amuran-configurator
go build -ldflags="-s -w" -o ..\dist\bin\amuran-cli.exe .\cmd\amuran-cli
```

```powershell
# Build signed release Android APK -> releases\AMURAN-Monitor-Android-v3.1.apk
powershell -NoProfile -ExecutionPolicy Bypass -File .\android\build-apk.ps1
```

---

## Security & Code Signing

See [SECURITY.md](SECURITY.md) for full details on cryptographic authentication, anti-hijack protections, and using [docs/Sign-AMURAN-LocalCert.ps1](docs/Sign-AMURAN-LocalCert.ps1) in managed classroom environments.
