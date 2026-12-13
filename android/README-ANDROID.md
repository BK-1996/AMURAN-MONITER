# AMURAN Monitor v3.1 — Android (Master · View-Only)

**Developed by:** BK  
**Reference Architecture:** [Veyon (GPLv2)](https://github.com/veyon/veyon)

## Strict Design Rules Implemented
1. **Master Role Only**: Android never runs as a Student agent or background screen sharer.
2. **Monitor Only (No Remote Control)**: Android can view student screens live (grid thumbnails + full-screen pinch-to-zoom & pan) and save local snapshots. Remote mouse/keyboard control, screen lock, power commands, file distribution, and app launch are completely absent by design.
3. **Zero Runtime Permission Prompts**: `AndroidManifest.xml` requests only normal install-time `INTERNET` and `ACCESS_NETWORK_STATE`. All `.amuranmaster` / `.pem` imports and `.amuranauth` / snapshot exports use Android's **Storage Access Framework (SAF)** system document picker (`ACTION_OPEN_DOCUMENT` / `ACTION_CREATE_DOCUMENT`).

## How Android Connects to Student PCs
1. **Same Classroom Wi-Fi (LAN)**:
   - Open the **Monitor** tab -> tap **Scan Class Wi-Fi (LAN)** (UDP broadcast port `12101`), or enter the Student PC's LAN IP (`:12100`) under **Relay & LAN**.
2. **Different ISP / Mobile Data (Easiest — Cloudflare Tunnel, No Phone VPN Needed)**:
   - On your PC Master Configurator, start **Cloudflare Tunnel** (`wss://...trycloudflare.com`).
   - Export `.amuranmaster` from Configurator (**Onboarding -> Export Android Bundle (.amuranmaster)...**).
   - Send `.amuranmaster` to your phone and import it under **Keys & Pair**. Android automatically receives the `wss://...` URL, RSA-4096 private key, Room ID, and 256-bit HMAC Room Secret.
3. **Different ISP via Tailscale Mesh**:
   - Run the official **Tailscale** app on your Android phone signed into the same Tailscale account, and set the Relay URL to `ws://<PC-Master-Tailscale-IP>:8443` (or direct Student Tailscale IP `:12100`).

## Building the APK
1. Open `AMURAN-Monitor\android` in **Android Studio** (or install Android SDK + Gradle and run `.\build-apk.ps1`).
2. Build output: `android\app\build\outputs\apk\debug\app-debug.apk`.
