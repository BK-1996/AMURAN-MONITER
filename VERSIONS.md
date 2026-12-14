# AMURAN Monitor — Version History & Restore Points

> **Recommended Download:** Always install the latest **v3.1 (`v3.1.2`)** instead of older archived builds (`v2.2`, `v2.1`, `v2.0-stable`).
> - **Windows PC Latest (Setup Wizard — Student / Master / Both):** [Download `AMURAN-Monitor-Setup.exe`](https://github.com/BK-1996/AMURAN-Moniter/raw/main/releases/AMURAN-Monitor-Setup.exe) (`releases/AMURAN-Monitor-Setup.exe`)
> - **Android Latest (Master Role Only · View-Only Monitoring for now):** [Download `AMURAN-Monitor-Android-v3.1.apk`](https://github.com/BK-1996/AMURAN-Moniter/raw/main/releases/AMURAN-Monitor-Android-v3.1.apk) (`releases/AMURAN-Monitor-Android-v3.1.apk`)

## Current / Archived Versions

| Version | Git Tag / Commit | Archive Location | Key Capabilities & Notes |
|---|---|---|---|
| **v3.1 (`v3.1.2`, Recommended)** | `v3.1` (`main`) | `releases/` & `releases/versions/v3.1/` & `android/` | Latest release: adds the **Android Master APK** (strictly Master role, **View-Only live screen monitoring** for now + persistent foreground service + heads-up Approve/Deny Uninstall alerts + mandatory Master Password on Android), adaptive slow-network streaming + manual `Auto / High / Med / Low` quality selector on PC & Android, silent Windows GUI `Subsystem=2` startup (`AMURANStudentKeepAlive`), PC optional password with offline/timeout fallback, and docked Android video player without overlays. |
| **v2.2** *(Legacy)* | `v2.2` (`7384d4e`) | `releases/versions/v2.2/` | Legacy PC build: pure native Windows WPF Desktop Applications (`AMURAN-Monitor.exe`, `AMURAN-Configurator.exe`, `AMURAN Student`), `.amuranauth` & `.veyonauth` / `.pem` support, permission-gated Tailscale & Cloudflare automation, and per-key `RoomSecret` Relay isolation. |
| **v2.1** *(Legacy)* | `v2.1` (`69b11a1`) | `releases/versions/v2.1/` | Legacy PC build: 1080p streaming, Task Scheduler recovery, and standalone Desktop App wrappers. |
| **v2.0-stable** *(Legacy)* | `v2.0-stable` (`d2a13e9`) | `releases/versions/v2.0-stable/` | Legacy PC build: GUI Setup Wizard with PC Role Separation (`student`, `master`, `both`), `AMURAN Configurator`, password-protected `.veyonauth`, and Uninstall permission guard. |

## How to Install Latest or Roll Back
- **Install latest v3.1 (Recommended):**
  - Windows PC: [`releases/AMURAN-Monitor-Setup.exe`](releases/AMURAN-Monitor-Setup.exe) ([Direct Raw Download](https://github.com/BK-1996/AMURAN-Moniter/raw/main/releases/AMURAN-Monitor-Setup.exe))
  - Android (**Master Role · View-Only**): [`releases/AMURAN-Monitor-Android-v3.1.apk`](releases/AMURAN-Monitor-Android-v3.1.apk) ([Direct Raw Download](https://github.com/BK-1996/AMURAN-Moniter/raw/main/releases/AMURAN-Monitor-Android-v3.1.apk))
- **Verify integrity:** Check SHA-256 hashes in [`releases/versions/v3.1/SHA256SUMS.txt`](releases/versions/v3.1/SHA256SUMS.txt).
- **Restore older source/archived installers (not recommended unless rolling back):** run `releases/versions/v2.2/AMURAN-Monitor-Setup.exe` or `git checkout v2.2` / `v2.1` / `v2.0-stable`.
