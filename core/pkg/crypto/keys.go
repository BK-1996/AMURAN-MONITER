package crypto

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	// VeyonRSAKeyBits matches QCA::KeyGenerator::createRSA(..., 0x1000) observed in authkeys.dll.
	VeyonRSAKeyBits = 4096
	// VeyonChallengeSize matches CryptoCore::generateChallenge() 0x80 (128 bytes) in veyon-core.dll.
	VeyonChallengeSize = 128
)

var validKeyNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// KeyInfo describes an installed authentication key.
type KeyInfo struct {
	Name        string `json:"name"`
	Type        string `json:"type"` // "private" | "public"
	Role        string `json:"role,omitempty"`
	Fingerprint string `json:"fingerprint"`
	Bits        int    `json:"bits"`
	Path        string `json:"path"`
	CreatedAt   string `json:"created_at,omitempty"`
}

// AuthorizedMaster represents a Master or Co-Master allowed to monitor/control an Agent.
type AuthorizedMaster struct {
	KeyName      string `json:"key_name"`
	Role         string `json:"role"` // "primary_master" | "co_master"
	PublicKeyPEM string `json:"public_key_pem"`
	Fingerprint  string `json:"fingerprint"`
}

// OnboardingDocument (.veyonauth) bundles Primary Master + optional Co-Master public keys
// along with WAN Relay / Tailscale / LAN connection info for zero-conf auto-connect.
type OnboardingDocument struct {
	Version           int                `json:"version"`
	Format            string             `json:"format"`
	KeyName           string             `json:"key_name"`
	PublicKeyPEM      string             `json:"public_key_pem"`
	Fingerprint       string             `json:"fingerprint"`
	RoomID            string             `json:"room_id,omitempty"`
	RelayToken        string             `json:"relay_token,omitempty"`
	AuthorizedMasters []AuthorizedMaster `json:"authorized_masters,omitempty"`
	RelayURL          string             `json:"relay_url,omitempty"`
	MasterHost        string             `json:"master_host,omitempty"`
	MasterPort        int                `json:"master_port,omitempty"`
	TailscaleIP       string             `json:"tailscale_ip,omitempty"`
	Location          string             `json:"location,omitempty"`
	AutoConnect       bool               `json:"auto_connect"`
	CreatedAt         string             `json:"created_at"`
}

// KeyStore manages Veyon-compatible PEM keys on disk.
type KeyStore struct {
	BaseDir string
}

func NewKeyStore(baseDir string) *KeyStore {
	return &KeyStore{BaseDir: baseDir}
}

func DefaultKeyStoreDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", "amuran-data", "keys")
	}
	return filepath.Join(home, ".amuran-monitor", "keys")
}

// RealVeyonSystemKeyDir returns the standard Windows Veyon ProgramData key path.
func RealVeyonSystemKeyDir() string {
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	return filepath.Join(pd, "Veyon", "keys")
}

func ValidateKeyName(name string) error {
	if !validKeyNameRe.MatchString(name) {
		return fmt.Errorf("invalid key name %q (use 1-64 chars: A-Z, a-z, 0-9, _, ., -)", name)
	}
	return nil
}

func (ks *KeyStore) PrivateKeyPath(name string) string {
	return filepath.Join(ks.BaseDir, "private", name, "key")
}

func (ks *KeyStore) PublicKeyPath(name string) string {
	return filepath.Join(ks.BaseDir, "public", name, "key")
}

func (ks *KeyStore) GenerateKeyPair(name string) (*KeyInfo, *KeyInfo, error) {
	if err := ValidateKeyName(name); err != nil {
		return nil, nil, err
	}
	privPath := ks.PrivateKeyPath(name)
	pubPath := ks.PublicKeyPath(name)
	if _, err := os.Stat(privPath); err == nil {
		return nil, nil, fmt.Errorf("private key %q already exists", name)
	}

	priv, err := rsa.GenerateKey(rand.Reader, VeyonRSAKeyBits)
	if err != nil {
		return nil, nil, fmt.Errorf("RSA-4096 generation failed: %w", err)
	}

	privPEM, err := EncodePrivateKeyPEM(priv)
	if err != nil {
		return nil, nil, err
	}
	pubPEM, err := EncodePublicKeyPEM(&priv.PublicKey)
	if err != nil {
		return nil, nil, err
	}

	if err := os.MkdirAll(filepath.Dir(privPath), 0700); err != nil {
		return nil, nil, err
	}
	if err := os.MkdirAll(filepath.Dir(pubPath), 0755); err != nil {
		return nil, nil, err
	}
	if err := os.WriteFile(privPath, privPEM, 0600); err != nil {
		return nil, nil, err
	}
	if err := os.WriteFile(pubPath, pubPEM, 0644); err != nil {
		return nil, nil, err
	}

	fp := PublicKeyFingerprint(&priv.PublicKey)
	now := time.Now().UTC().Format(time.RFC3339)
	return &KeyInfo{Name: name, Type: "private", Fingerprint: fp, Bits: VeyonRSAKeyBits, Path: privPath, CreatedAt: now},
		&KeyInfo{Name: name, Type: "public", Fingerprint: fp, Bits: VeyonRSAKeyBits, Path: pubPath, CreatedAt: now},
		nil
}

func EncodePrivateKeyPEM(priv *rsa.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), nil
}

func EncodePublicKeyPEM(pub *rsa.PublicKey) ([]byte, error) {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), nil
}

func ParsePrivateKeyPEM(data []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("invalid PEM data: no PEM block found")
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if rsaKey, ok := key.(*rsa.PrivateKey); ok {
			return rsaKey, nil
		}
		return nil, errors.New("key is not an RSA private key")
	}
	if rsaKey, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return rsaKey, nil
	}
	return nil, errors.New("unsupported private key format (expected PKCS#8 or PKCS#1 RSA PEM)")
}

func ParsePublicKeyPEM(data []byte) (*rsa.PublicKey, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("invalid PEM data: no PEM block found")
	}
	if key, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
		if rsaKey, ok := key.(*rsa.PublicKey); ok {
			return rsaKey, nil
		}
		return nil, errors.New("key is not an RSA public key")
	}
	if rsaKey, err := x509.ParsePKCS1PublicKey(block.Bytes); err == nil {
		return rsaKey, nil
	}
	return nil, errors.New("unsupported public key format (expected PKIX or PKCS#1 RSA PEM)")
}

func PublicKeyFingerprint(pub *rsa.PublicKey) string {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

func (ks *KeyStore) ImportPEM(name string, pemData []byte, overwrite bool) (*KeyInfo, error) {
	if err := ValidateKeyName(name); err != nil {
		return nil, err
	}
	if priv, err := ParsePrivateKeyPEM(pemData); err == nil {
		privPath := ks.PrivateKeyPath(name)
		if !overwrite {
			if _, err := os.Stat(privPath); err == nil {
				return nil, fmt.Errorf("private key %q already exists", name)
			}
		}
		normPriv, err := EncodePrivateKeyPEM(priv)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(privPath), 0700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(privPath, normPriv, 0600); err != nil {
			return nil, err
		}
		pubPath := ks.PublicKeyPath(name)
		if _, err := os.Stat(pubPath); os.IsNotExist(err) || overwrite {
			if pubPEM, err := EncodePublicKeyPEM(&priv.PublicKey); err == nil {
				_ = os.MkdirAll(filepath.Dir(pubPath), 0755)
				_ = os.WriteFile(pubPath, pubPEM, 0644)
			}
		}
		return &KeyInfo{
			Name:        name,
			Type:        "private",
			Fingerprint: PublicKeyFingerprint(&priv.PublicKey),
			Bits:        priv.N.BitLen(),
			Path:        privPath,
		}, nil
	}

	pub, err := ParsePublicKeyPEM(pemData)
	if err != nil {
		return nil, fmt.Errorf("failed to parse PEM as private or public RSA key: %w", err)
	}
	pubPath := ks.PublicKeyPath(name)
	if !overwrite {
		if _, err := os.Stat(pubPath); err == nil {
			return nil, fmt.Errorf("public key %q already exists", name)
		}
	}
	normPub, err := EncodePublicKeyPEM(pub)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(pubPath), 0755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(pubPath, normPub, 0644); err != nil {
		return nil, err
	}
	return &KeyInfo{
		Name:        name,
		Type:        "public",
		Fingerprint: PublicKeyFingerprint(pub),
		Bits:        pub.N.BitLen(),
		Path:        pubPath,
	}, nil
}

func (ks *KeyStore) ImportFromRealVeyon(realVeyonDir string) ([]KeyInfo, error) {
	if realVeyonDir == "" {
		realVeyonDir = RealVeyonSystemKeyDir()
	}
	var imported []KeyInfo
	for _, sub := range []string{"private", "public"} {
		dir := filepath.Join(realVeyonDir, sub)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			keyFile := filepath.Join(dir, e.Name(), "key")
			data, err := os.ReadFile(keyFile)
			if err != nil {
				continue
			}
			info, err := ks.ImportPEM(e.Name(), data, true)
			if err == nil && info != nil {
				imported = append(imported, *info)
			}
		}
	}
	if len(imported) == 0 {
		return nil, fmt.Errorf("no valid Veyon keys found in %s", realVeyonDir)
	}
	return imported, nil
}

func (ks *KeyStore) LoadPrivateKey(name string) (*rsa.PrivateKey, error) {
	data, err := os.ReadFile(ks.PrivateKeyPath(name))
	if err != nil {
		return nil, err
	}
	return ParsePrivateKeyPEM(data)
}

func (ks *KeyStore) LoadPublicKey(name string) (*rsa.PublicKey, error) {
	data, err := os.ReadFile(ks.PublicKeyPath(name))
	if err != nil {
		return nil, err
	}
	return ParsePublicKeyPEM(data)
}

func (ks *KeyStore) ExportPEM(name, keyType string) ([]byte, string, error) {
	var path string
	var filename string
	switch strings.ToLower(keyType) {
	case "private":
		path = ks.PrivateKeyPath(name)
		filename = fmt.Sprintf("%s_private_key.pem", name)
	case "public":
		path = ks.PublicKeyPath(name)
		filename = fmt.Sprintf("%s_public_key.pem", name)
	default:
		return nil, "", fmt.Errorf("invalid key type %q (expected private or public)", keyType)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	return data, filename, nil
}

func (ks *KeyStore) DeleteKey(name, keyType string) error {
	if err := ValidateKeyName(name); err != nil {
		return err
	}
	switch strings.ToLower(keyType) {
	case "private":
		return os.RemoveAll(filepath.Dir(ks.PrivateKeyPath(name)))
	case "public":
		return os.RemoveAll(filepath.Dir(ks.PublicKeyPath(name)))
	case "both", "":
		err1 := os.RemoveAll(filepath.Dir(ks.PrivateKeyPath(name)))
		err2 := os.RemoveAll(filepath.Dir(ks.PublicKeyPath(name)))
		if err1 != nil {
			return err1
		}
		return err2
	default:
		return fmt.Errorf("invalid key type %q", keyType)
	}
}

func (ks *KeyStore) ListKeys() ([]KeyInfo, error) {
	var out []KeyInfo
	for _, sub := range []string{"private", "public"} {
		dir := filepath.Join(ks.BaseDir, sub)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			keyFile := filepath.Join(dir, e.Name(), "key")
			data, err := os.ReadFile(keyFile)
			if err != nil {
				continue
			}
			st, _ := os.Stat(keyFile)
			mod := ""
			if st != nil {
				mod = st.ModTime().UTC().Format(time.RFC3339)
			}
			if sub == "private" {
				if priv, err := ParsePrivateKeyPEM(data); err == nil {
					out = append(out, KeyInfo{
						Name:        e.Name(),
						Type:        "private",
						Fingerprint: PublicKeyFingerprint(&priv.PublicKey),
						Bits:        priv.N.BitLen(),
						Path:        keyFile,
						CreatedAt:   mod,
					})
				}
			} else {
				if pub, err := ParsePublicKeyPEM(data); err == nil {
					out = append(out, KeyInfo{
						Name:        e.Name(),
						Type:        "public",
						Fingerprint: PublicKeyFingerprint(pub),
						Bits:        pub.N.BitLen(),
						Path:        keyFile,
						CreatedAt:   mod,
					})
				}
			}
		}
	}
	return out, nil
}

// CreateOnboardingDocument builds a .veyonauth v2 document with Primary Master + optional Co-Master(s).
func (ks *KeyStore) CreateOnboardingDocument(keyName, relayURL, masterHost string, masterPort int, tailscaleIP, location string, coMasters ...AuthorizedMaster) (*OnboardingDocument, error) {
	pub, err := ks.LoadPublicKey(keyName)
	if err != nil {
		priv, perr := ks.LoadPrivateKey(keyName)
		if perr != nil {
			return nil, fmt.Errorf("public key %q not found: %w", keyName, err)
		}
		pub = &priv.PublicKey
	}
	pubPEM, err := EncodePublicKeyPEM(pub)
	if err != nil {
		return nil, err
	}
	fp := PublicKeyFingerprint(pub)
	masters := []AuthorizedMaster{{
		KeyName:      keyName,
		Role:         "primary_master",
		PublicKeyPEM: string(pubPEM),
		Fingerprint:  fp,
	}}
	for _, cm := range coMasters {
		if cm.PublicKeyPEM == "" {
			continue
		}
		cmPub, err := ParsePublicKeyPEM([]byte(cm.PublicKeyPEM))
		if err != nil {
			return nil, fmt.Errorf("invalid co-master public key %q: %w", cm.KeyName, err)
		}
		if cm.Role == "" {
			cm.Role = "co_master"
		}
		cm.Fingerprint = PublicKeyFingerprint(cmPub)
		masters = append(masters, cm)
	}
	return &OnboardingDocument{
		Version:           2,
		Format:            "amuran-onboarding-v2",
		KeyName:           keyName,
		PublicKeyPEM:      string(pubPEM),
		Fingerprint:       fp,
		RoomID:            fp,
		AuthorizedMasters: masters,
		RelayURL:          relayURL,
		MasterHost:        masterHost,
		MasterPort:        masterPort,
		TailscaleIP:       tailscaleIP,
		Location:          location,
		AutoConnect:       true,
		CreatedAt:         time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func ParseOnboardingDocument(data []byte) (*OnboardingDocument, error) {
	var doc OnboardingDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("invalid onboarding document: %w", err)
	}
	if doc.KeyName == "" || doc.PublicKeyPEM == "" {
		return nil, errors.New("onboarding document missing key_name or public_key_pem")
	}
	pub, err := ParsePublicKeyPEM([]byte(doc.PublicKeyPEM))
	if err != nil {
		return nil, fmt.Errorf("invalid public key in onboarding document: %w", err)
	}
	if doc.Fingerprint == "" {
		doc.Fingerprint = PublicKeyFingerprint(pub)
	}
	if doc.RoomID == "" {
		doc.RoomID = doc.Fingerprint
	}
	if len(doc.AuthorizedMasters) == 0 {
		doc.AuthorizedMasters = []AuthorizedMaster{{
			KeyName:      doc.KeyName,
			Role:         "primary_master",
			PublicKeyPEM: doc.PublicKeyPEM,
			Fingerprint:  doc.Fingerprint,
		}}
	}
	return &doc, nil
}

// GenerateChallenge produces 128 cryptographically random bytes (Veyon CryptoCore::generateChallenge).
func GenerateChallenge() ([]byte, error) {
	buf := make([]byte, VeyonChallengeSize)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// SignChallenge signs arbitrary data (128-byte challenge or auth transcript) using RSA-4096 PKCS#1 v1.5 SHA-256.
func SignChallenge(priv *rsa.PrivateKey, data []byte) (string, error) {
	digest := sha256.Sum256(data)
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

// VerifyChallenge verifies a base64-encoded RSA PKCS#1 v1.5 SHA-256 signature.
func VerifyChallenge(pub *rsa.PublicKey, data []byte, sigB64 string) error {
	sig, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil {
		return err
	}
	digest := sha256.Sum256(data)
	return rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig)
}

// BuildAuthTranscript binds Challenge + AgentECDHPub + MasterECDHPub + MasterID
// so an attacker cannot replay signatures across sessions or swap ECDH keys (anti-MITM).
func BuildAuthTranscript(challenge []byte, agentECDHPub, masterECDHPub, masterID string) []byte {
	h := sha256.New()
	h.Write(challenge)
	h.Write([]byte("|"))
	h.Write([]byte(agentECDHPub))
	h.Write([]byte("|"))
	h.Write([]byte(masterECDHPub))
	h.Write([]byte("|"))
	h.Write([]byte(masterID))
	return h.Sum(nil)
}

// GenerateECDHKey creates an ephemeral P-256 ECDH key pair for Forward Secrecy.
func GenerateECDHKey() (*ecdh.PrivateKey, string, error) {
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", err
	}
	return priv, base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes()), nil
}

// DeriveAESGCMKey derives a 256-bit AES-GCM AEAD cipher from ECDH shared secret + challenge.
func DeriveAESGCMKey(priv *ecdh.PrivateKey, peerPubB64 string, challenge []byte) (cipher.AEAD, error) {
	peerBytes, err := base64.StdEncoding.DecodeString(peerPubB64)
	if err != nil {
		return nil, err
	}
	peerPub, err := ecdh.P256().NewPublicKey(peerBytes)
	if err != nil {
		return nil, err
	}
	shared, err := priv.ECDH(peerPub)
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	h.Write(shared)
	h.Write(challenge)
	h.Write([]byte("AMURAN-MONITOR-E2EE-V2"))
	key := h.Sum(nil)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// SealMessage encrypts plaintext with AES-256-GCM using a monotonic sequence number and direction tag.
func SealMessage(aead cipher.AEAD, direction byte, seq uint64, plaintext []byte) (string, error) {
	nonce := make([]byte, aead.NonceSize())
	nonce[0] = direction
	binary.BigEndian.PutUint64(nonce[4:], seq)
	ct := aead.Seal(nil, nonce, plaintext, nonce)
	return base64.StdEncoding.EncodeToString(ct), nil
}

// OpenMessage decrypts and authenticates an AES-256-GCM ciphertext with replay sequence check.
func OpenMessage(aead cipher.AEAD, direction byte, seq uint64, ctB64 string) ([]byte, error) {
	ct, err := base64.StdEncoding.DecodeString(ctB64)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	nonce[0] = direction
	binary.BigEndian.PutUint64(nonce[4:], seq)
	return aead.Open(nil, nonce, ct, nonce)
}
