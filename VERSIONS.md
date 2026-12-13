# AMURAN Monitor — Version History & Restore Points

## Current / Archived Versions

| Version | Git Tag / Commit | Archive Location | Key Capabilities & Notes |
|---|---|---|---|
| **v2.0-stable** | `v2.0-stable` (`d2a13e9`) | `releases/versions/v2.0-stable/` | GUI Setup Wizard with PC Role Separation (`student`, `master`, `both`), `AMURAN Configurator` supporting app, password-protected `.veyonauth`, Master permission guard on Uninstall, auto-reconnecting LAN loop, mutual Watchdog-Worker supervision. |
| **v2.1** | `v2.1` (`69b11a1`) | `releases/versions/v2.1/` | Sharp 1080p native-text screen streaming (`quality=82, maxW=1920`) + 2x2 area-averaged thumbnails, 1-minute per-user Task Scheduler keepalive recovery (`AMURANStudentKeepAlive`), faster 3s Wi-Fi/LAN reconnect, and standalone native Desktop App windows (`AMURAN Monitor`, `AMURAN Configurator`, `AMURAN Student`) with no browser tabs or address bar. |
| **v2.2** | `v2.2` (`7384d4e`) | `releases/versions/v2.2/` | Pure native Windows WPF Desktop Applications (`AMURAN-Monitor.exe`, `AMURAN-Configurator.exe`, `AMURAN Student`) with dark chrome &amp; custom emerald-black icons (zero Edge/browser required; external links open in default browser); primary `.amuranauth` (`amuran-auth-v3`) native format alongside `.veyonauth` &amp; Veyon `.pem`; native Windows **Save As** flow; permission-gated Tailscale &amp; Cloudflare automation; and unique per-key `RoomSecret` HMAC-SHA256 Relay isolation. |
| **v3.1** | `v3.1` (`main`) | `releases/` &amp; `releases/versions/v3.1/` &amp; `android/` | Adds the native **Android View-Only Master** project (`android/` — strictly Master role, Monitor-Only with pinch-to-zoom &amp; snapshots, zero runtime permission prompts via Storage Access Framework) + PC **Export Android Bundle (`.amuranmaster`)** in `AMURAN Configurator` &amp; `/api/master-bundle/*` + cross-ISP LAN/Tailscale/Cloudflare connection parity. |

## How to Roll Back or Deploy an Archived Version
- **Deploy latest v3.1 directly:** Run `releases/versions/v3.1/AMURAN-Monitor-Setup.exe` (or `releases/AMURAN-Monitor-Setup.exe`)
- **Deploy v2.2 directly:** Run `releases/versions/v2.2/AMURAN-Monitor-Setup.exe`
- **Deploy v2.1 directly:** Run `releases/versions/v2.1/AMURAN-Monitor-Setup.exe`
- **Deploy v2.0-stable directly:** Run `releases/versions/v2.0-stable/AMURAN-Monitor-Setup.exe`
- **Restore source to an earlier version:** `git checkout v2.1` or `git checkout v2.0-stable`
