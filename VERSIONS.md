# AMURAN Monitor — Version History & Restore Points

## Current / Archived Versions

| Version | Git Tag / Commit | Archive Location | Key Capabilities & Notes |
|---|---|---|---|
| **v2.0-stable** | `v2.0-stable` (`d2a13e9`) | `releases/versions/v2.0-stable/` | GUI Setup Wizard with PC Role Separation (`student`, `master`, `both`), `AMURAN Configurator` supporting app, password-protected `.veyonauth`, Master permission guard on Uninstall, auto-reconnecting LAN loop, mutual Watchdog-Worker supervision. |
| **v2.1** | `v2.1` (`main`) | `releases/` | Sharp 1080p native-text screen streaming (`quality=82, maxW=1920`) + 2x2 area-averaged thumbnails, 1-minute per-user Task Scheduler keepalive recovery (`AMURANStudentKeepAlive`), faster 3s Wi-Fi/LAN reconnect, and standalone native Desktop App windows (`AMURAN Monitor`, `AMURAN Configurator`, `AMURAN Student`) with no browser tabs or address bar. |

## How to Roll Back or Deploy an Archived Version
- **Deploy v2.0-stable directly:** Run `releases/versions/v2.0-stable/AMURAN-Monitor-Setup.exe`
- **Restore source to v2.0-stable:** `git checkout v2.0-stable`
