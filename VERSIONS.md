# AMURAN Monitor — Version History & Restore Points

## Current / Archived Versions

| Version | Git Tag / Commit | Archive Location | Key Capabilities & Notes |
|---|---|---|---|
| **v2.0-stable** | `v2.0-stable` (`d2a13e9`) | `releases/versions/v2.0-stable/` | GUI Setup Wizard with PC Role Separation (`student`, `master`, `both`), `AMURAN Configurator` supporting app, password-protected `.veyonauth`, Master permission guard on Uninstall, auto-reconnecting LAN loop, mutual Watchdog-Worker supervision. |
| **v2.1** | `v2.1` (`69b11a1`) | `releases/versions/v2.1/` | Sharp 1080p native-text screen streaming (`quality=82, maxW=1920`) + 2x2 area-averaged thumbnails, 1-minute per-user Task Scheduler keepalive recovery (`AMURANStudentKeepAlive`), faster 3s Wi-Fi/LAN reconnect, and standalone native Desktop App windows (`AMURAN Monitor`, `AMURAN Configurator`, `AMURAN Student`) with no browser tabs or address bar. |
| **v2.2** | `v2.2` (`main`) | `releases/` &amp; `releases/versions/v2.2/` | Primary `.amuranauth` (`amuran-auth-v3`) native format alongside full `.veyonauth` &amp; Veyon `.pem` compatibility; native Windows **Save As** dialog on key generation &amp; Student onboarding (zero manual copy/shell); permission-gated Tailscale &amp; Cloudflare Tunnel cross-ISP automation; and unique per-key 256-bit `RoomSecret` HMAC-SHA256 admission isolation on `amuran-relay`. |

## How to Roll Back or Deploy an Archived Version
- **Deploy latest v2.2 directly:** Run `releases/versions/v2.2/AMURAN-Monitor-Setup.exe` (or `releases/AMURAN-Monitor-Setup.exe`)
- **Deploy v2.1 directly:** Run `releases/versions/v2.1/AMURAN-Monitor-Setup.exe`
- **Deploy v2.0-stable directly:** Run `releases/versions/v2.0-stable/AMURAN-Monitor-Setup.exe`
- **Restore source to an earlier version:** `git checkout v2.1` or `git checkout v2.0-stable`
