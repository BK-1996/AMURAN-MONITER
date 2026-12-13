package com.bk.amuran.core;

import java.math.BigInteger;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.security.AlgorithmParameters;
import java.security.KeyFactory;
import java.security.KeyPair;
import java.security.KeyPairGenerator;
import java.security.MessageDigest;
import java.security.PrivateKey;
import java.security.PublicKey;
import java.security.SecureRandom;
import java.security.Signature;
import java.security.interfaces.ECPublicKey;
import java.security.interfaces.RSAPrivateCrtKey;
import java.security.interfaces.RSAPublicKey;
import java.security.spec.ECGenParameterSpec;
import java.security.spec.ECParameterSpec;
import java.security.spec.ECPoint;
import java.security.spec.ECPublicKeySpec;
import java.security.spec.PKCS8EncodedKeySpec;
import java.security.spec.RSAPublicKeySpec;
import java.security.spec.X509EncodedKeySpec;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import javax.crypto.Cipher;
import javax.crypto.KeyAgreement;
import javax.crypto.Mac;
import javax.crypto.SecretKeyFactory;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.PBEKeySpec;
import javax.crypto.spec.SecretKeySpec;

/**
 * Pure Java cryptographic implementation compatible with AMURAN Monitor v3.1 (Go core & Veyon RSA-4096).
 * Uses zero external libraries: standard Java JCE (RSA-4096, SHA256withRSA, ECDH P-256, AES-256-GCM, PBKDF2-SHA256).
 */
public final class AmuranCrypto {

    public static final int PBKDF2_ITERATIONS = 100000;
    public static final byte DIR_MASTER_TO_AGENT = 1;
    public static final byte DIR_AGENT_TO_MASTER = 2;

    public static final class PasswordRequiredException extends Exception {
        public final String keyName;
        public PasswordRequiredException(String keyName) {
            super("Import password is required for " + keyName);
            this.keyName = keyName;
        }
    }

    public static final class WrongPasswordException extends Exception {
        public WrongPasswordException() {
            super("Incorrect import password");
        }
    }

    public static final class MasterBundle {
        public String keyName = "";
        public String role = "view_only_master";
        public String privateKeyPem = "";
        public String publicKeyPem = "";
        public String fingerprint = "";
        public String roomId = "";
        public String roomSecret = "";
        public String relayUrl = "";
        public String masterHost = "";
        public String tailscaleIp = "";
        public String location = "";
    }

    private AmuranCrypto() {}

    public static MasterBundle parseMasterBundle(String json, String password) throws Exception {
        Map<String, Object> root = MiniJson.parseObject(json);
        MasterBundle b = new MasterBundle();
        b.keyName = MiniJson.str(root, "key_name");
        String role = MiniJson.str(root, "role");
        if (!role.isEmpty()) b.role = role;
        b.location = MiniJson.str(root, "location");

        boolean pwdProtected = MiniJson.bool(root, "password_protected", false);
        if (pwdProtected) {
            if (password == null || password.isEmpty()) {
                throw new PasswordRequiredException(b.keyName);
            }
            byte[] salt = Base64.getDecoder().decode(MiniJson.str(root, "salt_b64"));
            byte[] sealed = Base64.getDecoder().decode(MiniJson.str(root, "encrypted_payload"));
            if (sealed.length < 16) {
                throw new IllegalArgumentException("Corrupted encrypted master bundle payload");
            }
            byte[] aesKey = pbkdf2Sha256(password.toCharArray(), salt, PBKDF2_ITERATIONS, 32);
            byte[] nonce = new byte[12];
            System.arraycopy(sealed, 0, nonce, 0, 12);
            Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
            cipher.init(Cipher.DECRYPT_MODE, new SecretKeySpec(aesKey, "AES"), new GCMParameterSpec(128, nonce));
            byte[] plain;
            try {
                plain = cipher.doFinal(sealed, 12, sealed.length - 12);
            } catch (Exception ex) {
                throw new WrongPasswordException();
            }
            Map<String, Object> sec = MiniJson.parseObject(new String(plain, StandardCharsets.UTF_8));
            b.privateKeyPem = MiniJson.str(sec, "private_key_pem");
            b.publicKeyPem = MiniJson.str(sec, "public_key_pem");
            b.fingerprint = MiniJson.str(sec, "fingerprint");
            b.roomId = MiniJson.str(sec, "room_id");
            b.roomSecret = MiniJson.str(sec, "room_secret");
            b.relayUrl = MiniJson.str(sec, "relay_url");
            b.masterHost = MiniJson.str(sec, "master_host");
            b.tailscaleIp = MiniJson.str(sec, "tailscale_ip");
        } else {
            b.privateKeyPem = MiniJson.str(root, "private_key_pem");
            b.publicKeyPem = MiniJson.str(root, "public_key_pem");
            b.fingerprint = MiniJson.str(root, "fingerprint");
            b.roomId = MiniJson.str(root, "room_id");
            b.roomSecret = MiniJson.str(root, "room_secret");
            b.relayUrl = MiniJson.str(root, "relay_url");
            b.masterHost = MiniJson.str(root, "master_host");
            b.tailscaleIp = MiniJson.str(root, "tailscale_ip");
        }

        if (b.privateKeyPem.isEmpty()) {
            throw new IllegalArgumentException("Bundle missing private_key_pem");
        }
        PrivateKey priv = parsePrivateKeyPem(b.privateKeyPem);
        if (b.publicKeyPem.isEmpty()) {
            PublicKey pub = derivePublicFromPrivate(priv);
            b.publicKeyPem = encodePublicKeyPem(pub);
        }
        PublicKey pub = parsePublicKeyPem(b.publicKeyPem);
        if (b.fingerprint.isEmpty()) {
            b.fingerprint = publicKeyFingerprint(pub);
        }
        if (b.roomId.isEmpty()) {
            b.roomId = b.fingerprint;
        }
        return b;
    }

    public static MasterBundle generateNewMasterIdentity(String keyName, String location) throws Exception {
        KeyPairGenerator kpg = KeyPairGenerator.getInstance("RSA");
        kpg.initialize(4096, new SecureRandom());
        KeyPair kp = kpg.generateKeyPair();

        byte[] randSec = new byte[32];
        new SecureRandom().nextBytes(randSec);

        MasterBundle b = new MasterBundle();
        b.keyName = keyName;
        b.location = location != null && !location.isEmpty() ? location : "Lab-01";
        b.privateKeyPem = encodePrivateKeyPem(kp.getPrivate());
        b.publicKeyPem = encodePublicKeyPem(kp.getPublic());
        b.fingerprint = publicKeyFingerprint(kp.getPublic());
        b.roomId = b.fingerprint;
        b.roomSecret = bytesToHex(randSec);
        return b;
    }

    public static String createStudentOnboardingJson(MasterBundle b, String relayUrl, String importPassword) throws Exception {
        Map<String, Object> masterEntry = new LinkedHashMap<>();
        masterEntry.put("key_name", b.keyName);
        masterEntry.put("role", "primary_master");
        masterEntry.put("public_key_pem", b.publicKeyPem);
        masterEntry.put("fingerprint", b.fingerprint);
        List<Object> masters = new ArrayList<>();
        masters.add(masterEntry);

        Map<String, Object> doc = new LinkedHashMap<>();
        doc.put("version", 3);
        doc.put("format", "amuran-auth-v3");
        doc.put("key_name", b.keyName);
        doc.put("location", b.location.isEmpty() ? "Lab-01" : b.location);
        doc.put("network_mode", "auto");
        doc.put("preferred_transport", "auto");
        doc.put("auto_connect", true);
        doc.put("created_at", Instant.now().toString());

        if (importPassword != null && !importPassword.isEmpty()) {
            byte[] salt = new byte[16];
            new SecureRandom().nextBytes(salt);
            byte[] aesKey = pbkdf2Sha256(importPassword.toCharArray(), salt, PBKDF2_ITERATIONS, 32);

            Map<String, Object> sec = new LinkedHashMap<>();
            sec.put("public_key_pem", b.publicKeyPem);
            sec.put("fingerprint", b.fingerprint);
            sec.put("room_id", b.roomId);
            sec.put("room_secret", b.roomSecret);
            sec.put("authorized_masters", masters);
            if (relayUrl != null && !relayUrl.isEmpty()) sec.put("relay_url", relayUrl);
            if (!b.tailscaleIp.isEmpty()) sec.put("tailscale_ip", b.tailscaleIp);
            sec.put("preferred_transport", "auto");

            byte[] nonce = new byte[12];
            new SecureRandom().nextBytes(nonce);
            Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
            cipher.init(Cipher.ENCRYPT_MODE, new SecretKeySpec(aesKey, "AES"), new GCMParameterSpec(128, nonce));
            byte[] ct = cipher.doFinal(MiniJson.stringify(sec).getBytes(StandardCharsets.UTF_8));
            byte[] sealed = new byte[12 + ct.length];
            System.arraycopy(nonce, 0, sealed, 0, 12);
            System.arraycopy(ct, 0, sealed, 12, ct.length);

            doc.put("password_protected", true);
            doc.put("salt_b64", Base64.getEncoder().encodeToString(salt));
            doc.put("encrypted_payload", Base64.getEncoder().encodeToString(sealed));
        } else {
            doc.put("public_key_pem", b.publicKeyPem);
            doc.put("fingerprint", b.fingerprint);
            doc.put("room_id", b.roomId);
            doc.put("room_secret", b.roomSecret);
            doc.put("authorized_masters", masters);
            if (relayUrl != null && !relayUrl.isEmpty()) doc.put("relay_url", relayUrl);
            if (!b.tailscaleIp.isEmpty()) doc.put("tailscale_ip", b.tailscaleIp);
        }
        return MiniJson.stringifyPretty(doc);
    }

    public static PrivateKey parsePrivateKeyPem(String pem) throws Exception {
        boolean isPkcs1 = pem.contains("BEGIN RSA PRIVATE KEY");
        byte[] der = decodePemBlock(pem);
        KeyFactory kf = KeyFactory.getInstance("RSA");
        if (!isPkcs1) {
            try {
                return kf.generatePrivate(new PKCS8EncodedKeySpec(der));
            } catch (Exception ignored) {
                // Fall back to wrapping as PKCS#1 just in case
            }
        }
        byte[] pkcs8 = wrapPkcs1InPkcs8(der);
        return kf.generatePrivate(new PKCS8EncodedKeySpec(pkcs8));
    }

    public static PublicKey parsePublicKeyPem(String pem) throws Exception {
        byte[] der = decodePemBlock(pem);
        return KeyFactory.getInstance("RSA").generatePublic(new X509EncodedKeySpec(der));
    }

    public static PublicKey derivePublicFromPrivate(PrivateKey priv) throws Exception {
        if (priv instanceof RSAPrivateCrtKey) {
            RSAPrivateCrtKey crt = (RSAPrivateCrtKey) priv;
            return KeyFactory.getInstance("RSA").generatePublic(
                    new RSAPublicKeySpec(crt.getModulus(), crt.getPublicExponent()));
        }
        throw new IllegalArgumentException("Private key does not expose RSA CRT public exponent");
    }

    public static String encodePrivateKeyPem(PrivateKey priv) {
        String b64 = Base64.getMimeEncoder(64, new byte[]{'\n'}).encodeToString(priv.getEncoded());
        return "-----BEGIN PRIVATE KEY-----\n" + b64 + "\n-----END PRIVATE KEY-----\n";
    }

    public static String encodePublicKeyPem(PublicKey pub) {
        String b64 = Base64.getMimeEncoder(64, new byte[]{'\n'}).encodeToString(pub.getEncoded());
        return "-----BEGIN PUBLIC KEY-----\n" + b64 + "\n-----END PUBLIC KEY-----\n";
    }

    public static String publicKeyFingerprint(PublicKey pub) throws Exception {
        MessageDigest md = MessageDigest.getInstance("SHA-256");
        return bytesToHex(md.digest(pub.getEncoded()));
    }

    public static String computeRoomAdmitTag(String roomSecret, String roomId) throws Exception {
        if (roomSecret == null || roomSecret.isEmpty() || roomId == null || roomId.isEmpty()) {
            return "";
        }
        Mac mac = Mac.getInstance("HmacSHA256");
        mac.init(new SecretKeySpec(roomSecret.getBytes(StandardCharsets.UTF_8), "HmacSHA256"));
        byte[] tag = mac.doFinal(("amuran-room-admit:" + roomId).getBytes(StandardCharsets.UTF_8));
        return bytesToHex(tag);
    }

    public static KeyPair generateECDHKey() throws Exception {
        KeyPairGenerator kpg = KeyPairGenerator.getInstance("EC");
        kpg.initialize(new ECGenParameterSpec("secp256r1"), new SecureRandom());
        return kpg.generateKeyPair();
    }

    public static String ecdhPublic65BBase64(ECPublicKey pub) {
        ECPoint w = pub.getW();
        byte[] x = unsignedFixed32(w.getAffineX());
        byte[] y = unsignedFixed32(w.getAffineY());
        byte[] out = new byte[65];
        out[0] = 0x04;
        System.arraycopy(x, 0, out, 1, 32);
        System.arraycopy(y, 0, out, 33, 32);
        return Base64.getEncoder().encodeToString(out);
    }

    public static byte[] buildAuthTranscript(byte[] challenge, String agentECDHPubB64, String masterECDHPubB64, String masterId) throws Exception {
        MessageDigest md = MessageDigest.getInstance("SHA-256");
        md.update(challenge);
        md.update((byte) '|');
        md.update(agentECDHPubB64.getBytes(StandardCharsets.UTF_8));
        md.update((byte) '|');
        md.update(masterECDHPubB64.getBytes(StandardCharsets.UTF_8));
        md.update((byte) '|');
        md.update(masterId.getBytes(StandardCharsets.UTF_8));
        return md.digest();
    }

    /**
     * Matches Go crypto.SignChallenge: SHA256withRSA signs SHA-256(transcript).
     */
    public static String signChallenge(PrivateKey rsaPriv, byte[] transcript) throws Exception {
        Signature sig = Signature.getInstance("SHA256withRSA");
        sig.initSign(rsaPriv, new SecureRandom());
        sig.update(transcript);
        return Base64.getEncoder().encodeToString(sig.sign());
    }

    public static SecretKeySpec deriveAesGcmKey(PrivateKey ecdhPriv, String peerPubB64, byte[] challenge) throws Exception {
        byte[] peerBytes = Base64.getDecoder().decode(peerPubB64);
        if (peerBytes.length != 65 || peerBytes[0] != 0x04) {
            throw new IllegalArgumentException("Expected 65-byte uncompressed P-256 ECDH key, got " + peerBytes.length);
        }
        byte[] xBytes = new byte[32];
        byte[] yBytes = new byte[32];
        System.arraycopy(peerBytes, 1, xBytes, 0, 32);
        System.arraycopy(peerBytes, 33, yBytes, 0, 32);
        ECPoint pt = new ECPoint(new BigInteger(1, xBytes), new BigInteger(1, yBytes));

        AlgorithmParameters params = AlgorithmParameters.getInstance("EC");
        params.init(new ECGenParameterSpec("secp256r1"));
        ECParameterSpec ecSpec = params.getParameterSpec(ECParameterSpec.class);
        PublicKey peerPub = KeyFactory.getInstance("EC").generatePublic(new ECPublicKeySpec(pt, ecSpec));

        KeyAgreement ka = KeyAgreement.getInstance("ECDH");
        ka.init(ecdhPriv);
        ka.doPhase(peerPub, true);
        byte[] shared = ka.generateSecret();

        MessageDigest md = MessageDigest.getInstance("SHA-256");
        md.update(shared);
        md.update(challenge);
        md.update("AMURAN-MONITOR-E2EE-V2".getBytes(StandardCharsets.UTF_8));
        return new SecretKeySpec(md.digest(), "AES");
    }

    public static String sealMessage(SecretKeySpec aesKey, byte direction, long seq, byte[] plaintext) throws Exception {
        byte[] nonce = buildNonce(direction, seq);
        Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
        cipher.init(Cipher.ENCRYPT_MODE, aesKey, new GCMParameterSpec(128, nonce));
        cipher.updateAAD(nonce);
        return Base64.getEncoder().encodeToString(cipher.doFinal(plaintext));
    }

    public static byte[] openMessage(SecretKeySpec aesKey, byte direction, long seq, String ciphertextB64) throws Exception {
        byte[] nonce = buildNonce(direction, seq);
        byte[] ct = Base64.getDecoder().decode(ciphertextB64);
        Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
        cipher.init(Cipher.DECRYPT_MODE, aesKey, new GCMParameterSpec(128, nonce));
        cipher.updateAAD(nonce);
        return cipher.doFinal(ct);
    }

    private static byte[] buildNonce(byte direction, long seq) {
        ByteBuffer bb = ByteBuffer.allocate(12);
        bb.put(direction);
        bb.put((byte) 0);
        bb.put((byte) 0);
        bb.put((byte) 0);
        bb.putLong(seq);
        return bb.array();
    }

    private static byte[] pbkdf2Sha256(char[] password, byte[] salt, int iterations, int keyBytes) throws Exception {
        SecretKeyFactory skf = SecretKeyFactory.getInstance("PBKDF2WithHmacSHA256");
        PBEKeySpec spec = new PBEKeySpec(password, salt, iterations, keyBytes * 8);
        return skf.generateSecret(spec).getEncoded();
    }

    private static byte[] decodePemBlock(String pem) {
        StringBuilder b64 = new StringBuilder();
        for (String line : pem.split("\\r?\\n")) {
            String trimmed = line.trim();
            if (trimmed.isEmpty() || trimmed.startsWith("-----BEGIN") || trimmed.startsWith("-----END")) {
                continue;
            }
            b64.append(trimmed);
        }
        return Base64.getDecoder().decode(b64.toString());
    }

    private static byte[] wrapPkcs1InPkcs8(byte[] pkcs1) {
        int pkcs1Len = pkcs1.length;
        byte[] pkcs1OctetPrefix = encodeDerHeader((byte) 0x04, pkcs1Len);
        int innerBodyLen = 3 + 15 + pkcs1OctetPrefix.length + pkcs1Len;
        byte[] seqPrefix = encodeDerHeader((byte) 0x30, innerBodyLen);

        ByteBuffer bb = ByteBuffer.allocate(seqPrefix.length + innerBodyLen);
        bb.put(seqPrefix);
        bb.put(new byte[]{0x02, 0x01, 0x00}); // version = 0
        // AlgorithmIdentifier rsaEncryption (1.2.840.113549.1.1.1) + NULL
        bb.put(new byte[]{
            0x30, 0x0d,
            0x06, 0x09, 0x2a, (byte) 0x86, 0x48, (byte) 0x86, (byte) 0xf7, 0x0d, 0x01, 0x01, 0x01,
            0x05, 0x00
        });
        bb.put(pkcs1OctetPrefix);
        bb.put(pkcs1);
        return bb.array();
    }

    private static byte[] encodeDerHeader(byte tag, int len) {
        if (len < 128) return new byte[]{tag, (byte) len};
        if (len <= 0xFF) return new byte[]{tag, (byte) 0x81, (byte) len};
        return new byte[]{tag, (byte) 0x82, (byte) ((len >> 8) & 0xFF), (byte) (len & 0xFF)};
    }

    private static byte[] unsignedFixed32(BigInteger v) {
        byte[] raw = v.toByteArray();
        byte[] out = new byte[32];
        if (raw.length == 32) return raw;
        if (raw.length > 32) {
            System.arraycopy(raw, raw.length - 32, out, 0, 32);
        } else {
            System.arraycopy(raw, 0, out, 32 - raw.length, raw.length);
        }
        return out;
    }

    private static String bytesToHex(byte[] b) {
        char[] hex = "0123456789abcdef".toCharArray();
        char[] out = new char[b.length * 2];
        for (int i = 0; i < b.length; i++) {
            int v = b[i] & 0xFF;
            out[i * 2] = hex[v >>> 4];
            out[i * 2 + 1] = hex[v & 0x0F];
        }
        return new String(out);
    }
}
