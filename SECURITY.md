# Security Policy & Architecture

## Cryptographic Guarantees

1. **Fail-Closed Endpoint Policy**: `amuran-agent` refuses all remote commands, remote input, and screen frame streaming unless at least one authorized Master RSA-4096 public key is installed.
2. **RSA-4096 Mutual Challenge-Response**: Each session requires signing a 128-byte random challenge + ephemeral ECDH transcript (`SHA-256(challenge || agentECDH || masterECDH || masterID)`).
3. **End-to-End Encryption (ECDH P-256 + AES-256-GCM)**: Screen frames, inputs, screenshots, and files are encrypted end-to-end per Master session using strictly monotonic `uint64` nonces to prevent replay or relay inspection.
4. **Anti-Trojan File Transfer Guard**: `DistributeFiles` enforces `filepath.Base` sanitization, a 25 MB payload limit, and blocks executable/script extensions (`.exe`, `.bat`, `.cmd`, `.ps1`, `.vbs`, `.js`, `.scr`, `.msi`, `.dll`, `.hta`, `.reg`).
5. **Brute-Force Lockout**: 3 failed authentication attempts trigger a 60-second peer lockout.
6. **Optional View-Only Mode**: Passing `--read-only` to `amuran-agent` disables remote mouse/keyboard input, application launch, and power controls.

## Reporting a Vulnerability

Please open a private security advisory in the repository or contact the maintainer (**BK**) with reproduction steps.
