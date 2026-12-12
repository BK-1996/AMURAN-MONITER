# Third-Party Notices & Reference Attribution

## Veyon (Virtual Eye On Networks)
- **Repository**: https://github.com/veyon/veyon
- **Copyright**: Copyright (c) 2004–2026 Tobias Junghans / Veyon Solutions
- **License**: GNU General Public License v2.0 (GPLv2) — see [LICENSE](LICENSE)

AMURAN Monitor was developed by **BK** as a clean-room Go and Web UI reimplementation referencing Veyon's public architecture, 4096-bit RSA PEM authentication key structure, 128-byte challenge-response mechanism, and feature UUID registry so administrators can migrate or interoperate with standard Veyon `.pem` key pairs.

## Cryptography & Standards
- Standard PKCS#8 / PKIX RSA-4096 PEM encoding, ECDH NIST P-256, AES-256-GCM AEAD, and RFC 6455 WebSockets implemented via the Go standard library (`crypto/*`, `net/http`).
