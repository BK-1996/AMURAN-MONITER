package crypto

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
)

func TestKeyGenExportImportAndChallengeAuth(t *testing.T) {
	dir := t.TempDir()
	ks := NewKeyStore(dir)

	privInfo, pubInfo, err := ks.GenerateKeyPair("testlab")
	if err != nil {
		t.Fatalf("GenerateKeyPair failed: %v", err)
	}
	if privInfo.Bits != 4096 || pubInfo.Bits != 4096 {
		t.Fatalf("expected 4096-bit keys, got %d/%d", privInfo.Bits, pubInfo.Bits)
	}
	if privInfo.Fingerprint != pubInfo.Fingerprint {
		t.Fatalf("fingerprint mismatch: %s != %s", privInfo.Fingerprint, pubInfo.Fingerprint)
	}

	privPEM, privName, err := ks.ExportPEM("testlab", "private")
	if err != nil || privName != "testlab_private_key.pem" {
		t.Fatalf("ExportPEM private failed: %v (%s)", err, privName)
	}
	pubPEM, pubName, err := ks.ExportPEM("testlab", "public")
	if err != nil || pubName != "testlab_public_key.pem" {
		t.Fatalf("ExportPEM public failed: %v (%s)", err, pubName)
	}

	ks2 := NewKeyStore(t.TempDir())
	impPriv, err := ks2.ImportPEM("imported", privPEM, true)
	if err != nil || impPriv.Fingerprint != privInfo.Fingerprint {
		t.Fatalf("ImportPEM private failed: %v", err)
	}
	impPub, err := ks2.ImportPEM("imported_pub", pubPEM, true)
	if err != nil || impPub.Fingerprint != pubInfo.Fingerprint {
		t.Fatalf("ImportPEM public failed: %v", err)
	}

	// Co-Master key pair
	coPrivInfo, _, err := ks.GenerateKeyPair("comaster")
	if err != nil {
		t.Fatalf("Co-Master GenerateKeyPair failed: %v", err)
	}
	coPubPEM, _, err := ks.ExportPEM("comaster", "public")
	if err != nil {
		t.Fatalf("Co-Master ExportPEM failed: %v", err)
	}

	// Dual-Master Onboarding document roundtrip
	doc, err := ks.CreateOnboardingDocument("testlab", "ws://relay.example.com:8443", "", 11100, "", "Lab-A",
		AuthorizedMaster{KeyName: "comaster", Role: "co_master", PublicKeyPEM: string(coPubPEM)})
	if err != nil {
		t.Fatalf("CreateOnboardingDocument failed: %v", err)
	}
	if len(doc.AuthorizedMasters) != 2 {
		t.Fatalf("expected 2 authorized masters (Primary + Co-Master), got %d", len(doc.AuthorizedMasters))
	}
	if doc.AuthorizedMasters[1].Fingerprint != coPrivInfo.Fingerprint {
		t.Fatalf("co-master fingerprint mismatch")
	}

	// Test RSA-4096 Auth Transcript + ECDH P-256 + AES-256-GCM E2EE + Anti-Tamper
	ch, err := GenerateChallenge()
	if err != nil || len(ch) != 128 {
		t.Fatalf("GenerateChallenge failed: len=%d err=%v", len(ch), err)
	}
	agentECDH, agentPub, err := GenerateECDHKey()
	if err != nil {
		t.Fatalf("agent GenerateECDHKey failed: %v", err)
	}
	masterECDH, masterPub, err := GenerateECDHKey()
	if err != nil {
		t.Fatalf("master GenerateECDHKey failed: %v", err)
	}

	transcript := BuildAuthTranscript(ch, agentPub, masterPub, "master-01")
	priv, _ := ks2.LoadPrivateKey("imported")
	pub, _ := ks2.LoadPublicKey("imported_pub")
	sig, err := SignChallenge(priv, transcript)
	if err != nil {
		t.Fatalf("SignChallenge failed: %v", err)
	}
	if err := VerifyChallenge(pub, transcript, sig); err != nil {
		t.Fatalf("VerifyChallenge failed: %v", err)
	}

	// MITM / tampered masterID must fail RSA verification
	tamperedTranscript := BuildAuthTranscript(ch, agentPub, masterPub, "attacker-99")
	if err := VerifyChallenge(pub, tamperedTranscript, sig); err == nil {
		t.Fatalf("SECURITY FAILURE: tampered transcript verified!")
	}

	// Wrong key must fail RSA verification
	coPriv, _ := ks.LoadPrivateKey("comaster")
	wrongSig, _ := SignChallenge(coPriv, transcript)
	if err := VerifyChallenge(pub, transcript, wrongSig); err == nil {
		t.Fatalf("SECURITY FAILURE: wrong RSA key verified!")
	}

	// AES-256-GCM E2EE session test
	aeadMaster, err := DeriveAESGCMKey(masterECDH, agentPub, ch)
	if err != nil {
		t.Fatalf("master DeriveAESGCMKey failed: %v", err)
	}
	aeadAgent, err := DeriveAESGCMKey(agentECDH, masterPub, ch)
	if err != nil {
		t.Fatalf("agent DeriveAESGCMKey failed: %v", err)
	}
	msg := []byte(`{"feature_uid":"screen_lock","action":"start"}`)
	ct, err := SealMessage(aeadMaster, 1, 1, msg)
	if err != nil {
		t.Fatalf("SealMessage failed: %v", err)
	}
	pt, err := OpenMessage(aeadAgent, 1, 1, ct)
	if err != nil || !bytes.Equal(pt, msg) {
		t.Fatalf("OpenMessage failed: %v", err)
	}
	// Replay/wrong sequence must fail AEAD tag check
	if _, err := OpenMessage(aeadAgent, 1, 2, ct); err == nil {
		t.Fatalf("SECURITY FAILURE: out-of-sequence nonce decrypted!")
	}
}

func TestPasswordProtectionAndProtectedOnboarding(t *testing.T) {
	encoded, err := HashPassword("MasterPass#2026")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !VerifyPassword("MasterPass#2026", encoded) {
		t.Fatalf("VerifyPassword rejected valid password")
	}
	if VerifyPassword("wrong-pass", encoded) {
		t.Fatalf("VerifyPassword accepted invalid password")
	}

	dir := t.TempDir()
	ks := NewKeyStore(dir)
	if _, _, err := ks.GenerateKeyPair("securelab"); err != nil {
		t.Fatalf("GenerateKeyPair failed: %v", err)
	}

	doc, err := ks.CreateProtectedOnboardingDocument(
		"securelab",
		"ws://relay.example.com:8443",
		"",
		12100,
		"",
		"Lab-B",
		"",
		"ImportSecret!99",
	)
	if err != nil {
		t.Fatalf("CreateProtectedOnboardingDocument failed: %v", err)
	}
	if !doc.PasswordProtected || doc.NetworkMode != "auto" || doc.AdminHashB64 == "" {
		t.Fatalf("unexpected protected doc metadata: protected=%v mode=%q adminHashLen=%d",
			doc.PasswordProtected, doc.NetworkMode, len(doc.AdminHashB64))
	}
	if doc.PublicKeyPEM != "" || len(doc.AuthorizedMasters) != 0 {
		t.Fatalf("expected plaintext secrets to be omitted from protected envelope")
	}

	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}

	if _, err := ParseOnboardingDocumentWithPassword(raw, ""); !errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("expected ErrPasswordRequired for empty password, got %v", err)
	}
	if _, err := ParseOnboardingDocumentWithPassword(raw, "WrongSecret"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("expected ErrWrongPassword for wrong password, got %v", err)
	}

	dec, err := ParseOnboardingDocumentWithPassword(raw, "ImportSecret!99")
	if err != nil {
		t.Fatalf("ParseOnboardingDocumentWithPassword failed: %v", err)
	}
	if dec.NetworkMode != "auto" || dec.KeyName != "securelab" || len(dec.AuthorizedMasters) != 1 || dec.PublicKeyPEM == "" {
		t.Fatalf("unexpected decrypted doc fields: %+v", dec)
	}
	if !VerifyPassword("ImportSecret!99", dec.AdminHashB64) {
		t.Fatalf("decrypted doc AdminHashB64 failed VerifyPassword")
	}
}

func TestAmuranAuthPrimaryAndRoomAdmission(t *testing.T) {
	dir := t.TempDir()
	ks := NewKeyStore(dir)
	if _, _, err := ks.GenerateKeyPair("amuranlab"); err != nil {
		t.Fatalf("GenerateKeyPair failed: %v", err)
	}

	sec1, err := ks.EnsureRoomSecret("amuranlab")
	if err != nil || len(sec1) < 32 {
		t.Fatalf("EnsureRoomSecret failed: err=%v len=%d", err, len(sec1))
	}
	sec2, err := ks.EnsureRoomSecret("amuranlab")
	if err != nil || sec1 != sec2 {
		t.Fatalf("EnsureRoomSecret did not persist consistently: %q vs %q", sec1, sec2)
	}

	doc, err := ks.CreateOnboardingDocumentWithOptions(OnboardingOptions{
		KeyName:            "amuranlab",
		RelayURL:           "ws://100.64.0.10:8443",
		Location:           "Lab-C",
		NetworkMode:        "auto",
		PreferredTransport: "tailscale",
		ImportPassword:     "AmuranPass!1",
		VeyonCompat:        false,
	})
	if err != nil {
		t.Fatalf("CreateOnboardingDocumentWithOptions failed: %v", err)
	}
	if doc.Format != "amuran-auth-v3" || doc.PreferredTransport != "tailscale" {
		t.Fatalf("unexpected primary .amuranauth format/transport: %+v", doc)
	}

	raw, _ := json.Marshal(doc)
	dec, err := ParseOnboardingDocumentWithPassword(raw, "AmuranPass!1")
	if err != nil {
		t.Fatalf("ParseOnboardingDocumentWithPassword(.amuranauth) failed: %v", err)
	}
	if dec.RoomSecret != sec1 || dec.PreferredTransport != "tailscale" {
		t.Fatalf("decrypted .amuranauth missing room_secret or preferred_transport")
	}

	tagA := ComputeRoomAdmitTag(dec.RoomSecret, dec.RoomID)
	tagB := ComputeRoomAdmitTag(dec.RoomSecret, dec.RoomID)
	tagOther := ComputeRoomAdmitTag("other-secret", dec.RoomID)
	if tagA == "" || tagA != tagB || tagA == tagOther {
		t.Fatalf("ComputeRoomAdmitTag mismatch: A=%q B=%q other=%q", tagA, tagB, tagOther)
	}
}

func TestMasterBundleCreationAndDecryption(t *testing.T) {
	ks := NewKeyStore(t.TempDir())
	if _, _, err := ks.GenerateKeyPair("androidmaster"); err != nil {
		t.Fatalf("GenerateKeyPair failed: %v", err)
	}
	doc, err := ks.CreateMasterBundleDocument(MasterBundleOptions{
		KeyName:     "androidmaster",
		RelayURL:    "wss://demo.trycloudflare.com/ws",
		MasterHost:  "192.168.1.50",
		TailscaleIP: "100.64.0.25",
		Location:    "Lab-Android",
		Password:    "BundlePass!99",
	})
	if err != nil {
		t.Fatalf("CreateMasterBundleDocument failed: %v", err)
	}
	if doc.Format != "amuran-master-v1" || doc.Role != "view_only_master" || !doc.PasswordProtected {
		t.Fatalf("unexpected master bundle header: %+v", doc)
	}
	if doc.PrivateKeyPEM != "" || doc.RoomSecret != "" {
		t.Fatalf("password-protected master bundle must not leak plaintext key or room_secret")
	}

	raw, _ := json.Marshal(doc)
	if _, err := ParseMasterBundleDocument(raw); !errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("expected ErrPasswordRequired, got %v", err)
	}
	if _, err := ParseMasterBundleDocumentWithPassword(raw, "wrong"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("expected ErrWrongPassword, got %v", err)
	}
	dec, err := ParseMasterBundleDocumentWithPassword(raw, "BundlePass!99")
	if err != nil {
		t.Fatalf("ParseMasterBundleDocumentWithPassword failed: %v", err)
	}
	if dec.PrivateKeyPEM == "" || dec.RoomID == "" || dec.RoomSecret == "" || dec.RelayURL != "wss://demo.trycloudflare.com/ws" {
		t.Fatalf("decrypted master bundle missing fields: %+v", dec)
	}
	if _, err := ParsePrivateKeyPEM([]byte(dec.PrivateKeyPEM)); err != nil {
		t.Fatalf("ParsePrivateKeyPEM failed on decrypted bundle: %v", err)
	}
}
