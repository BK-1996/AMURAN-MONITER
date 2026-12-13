package crypto

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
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
	pbkdf2Iterations   = 100000
)

var validKeyNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

type KeyInfo struct {
	Name        string `json:"name"`
	Type        string `json:"type"` // "private" | "public"
	Role        string `json:"role,omitempty"`
	Fingerprint string `json:"fingerprint"`
	Bits        int    `json:"bits"`
	Path        string `json:"path"`
	CreatedAt   string `json:"created_at,omitempty"`
}

type AuthorizedMaster struct {
	KeyName      string `json:"key_name"`
	Role         string `json:"role"` // "primary_master" | "co_master"
	PublicKeyPEM string `json:"public_key_pem"`
	Fingerprint  string `json:"fingerprint"`
}

// OnboardingDocument (.amuranauth primary, .veyonauth compatible) bundles Primary Master + optional Co-Master public keys,
// unique per-room HMAC admission secret, network mode ("auto" default or "lan_only"), and admin unlock hash.
// When created with an Import Password, EncryptedPayload protects the keys with PBKDF2-SHA256 + AES-256-GCM.
type OnboardingDocument struct {
	Version            int                `json:"version"`
	Format             string             `json:"format"` // "amuran-auth-v3" (primary .amuranauth) | "amuran-onboarding-v3" (.veyonauth)
	KeyName            string             `json:"key_name"`
	Location           string             `json:"location,omitempty"`
	NetworkMode        string             `json:"network_mode,omitempty"`        // "auto" (default: Any Network) | "lan_only"
	PreferredTransport string             `json:"preferred_transport,omitempty"` // "auto" | "tailscale" | "cloudflare"
	PasswordProtected  bool               `json:"password_protected,omitempty"`
	SaltB64            string             `json:"salt_b64,omitempty"`
	EncryptedPayload   string             `json:"encrypted_payload,omitempty"`
	AdminHashB64       string             `json:"admin_hash_b64,omitempty"`
	PublicKeyPEM       string             `json:"public_key_pem,omitempty"`
	Fingerprint        string             `json:"fingerprint,omitempty"`
	RoomID             string             `json:"room_id,omitempty"`
	RoomSecret         string             `json:"room_secret,omitempty"`
	RelayToken         string             `json:"relay_token,omitempty"`
	AuthorizedMasters  []AuthorizedMaster `json:"authorized_masters,omitempty"`
	RelayURL           string             `json:"relay_url,omitempty"`
	MasterHost         string             `json:"master_host,omitempty"`
	MasterPort         int                `json:"master_port,omitempty"`
	TailscaleIP        string             `json:"tailscale_ip,omitempty"`
	AutoConnect        bool               `json:"auto_connect"`
	CreatedAt          string             `json:"created_at"`
}

type onboardingSecretPayload struct {
	PublicKeyPEM       string             `json:"public_key_pem"`
	Fingerprint        string             `json:"fingerprint"`
	RoomID             string             `json:"room_id"`
	RoomSecret         string             `json:"room_secret,omitempty"`
	AuthorizedMasters  []AuthorizedMaster `json:"authorized_masters"`
	RelayURL           string             `json:"relay_url,omitempty"`
	MasterHost         string             `json:"master_host,omitempty"`
	MasterPort         int                `json:"master_port,omitempty"`
	TailscaleIP        string             `json:"tailscale_ip,omitempty"`
	PreferredTransport string             `json:"preferred_transport,omitempty"`
	AdminHashB64       string             `json:"admin_hash_b64,omitempty"`
}

// OnboardingOptions configures primary .amuranauth or compatible .veyonauth creation.
type OnboardingOptions struct {
	KeyName            string
	RelayURL           string
	MasterHost         string
	MasterPort         int
	TailscaleIP        string
	Location           string
	NetworkMode        string
	PreferredTransport string
	ImportPassword     string
	VeyonCompat        bool
	CoMasters          []AuthorizedMaster
}

// MasterBundleDocument (.amuranmaster) exports a Master private+public keypair, RoomID, RoomSecret,
// and Relay/LAN connection metadata so Android (or secondary View-Only Master devices) can pair cleanly.
type MasterBundleDocument struct {
	Version           int    `json:"version"`
	Format            string `json:"format"` // "amuran-master-v1"
	Role              string `json:"role"`   // "view_only_master"
	KeyName           string `json:"key_name"`
	PasswordProtected bool   `json:"password_protected,omitempty"`
	SaltB64           string `json:"salt_b64,omitempty"`
	EncryptedPayload  string `json:"encrypted_payload,omitempty"`
	PrivateKeyPEM     string `json:"private_key_pem,omitempty"`
	PublicKeyPEM      string `json:"public_key_pem,omitempty"`
	Fingerprint       string `json:"fingerprint,omitempty"`
	RoomID            string `json:"room_id,omitempty"`
	RoomSecret        string `json:"room_secret,omitempty"`
	RelayURL          string `json:"relay_url,omitempty"`
	MasterHost        string `json:"master_host,omitempty"`
	TailscaleIP       string `json:"tailscale_ip,omitempty"`
	Location          string `json:"location,omitempty"`
	CreatedAt         string `json:"created_at"`
}

type masterBundleSecretPayload struct {
	PrivateKeyPEM string `json:"private_key_pem"`
	PublicKeyPEM  string `json:"public_key_pem"`
	Fingerprint   string `json:"fingerprint"`
	RoomID        string `json:"room_id"`
	RoomSecret    string `json:"room_secret"`
	RelayURL      string `json:"relay_url,omitempty"`
	MasterHost    string `json:"master_host,omitempty"`
	TailscaleIP   string `json:"tailscale_ip,omitempty"`
}

// MasterBundleOptions configures .amuranmaster bundle export for Android view-only pairing.
type MasterBundleOptions struct {
	KeyName     string
	RelayURL    string
	MasterHost  string
	TailscaleIP string
	Location    string
	Password    string
}

var ErrPasswordRequired = errors.New("import password is required for this onboarding document")
var ErrWrongPassword = errors.New("incorrect import password")

// pbkdf2SHA256 implements RFC 2898 PBKDF2 with HMAC-SHA256 using only Go stdlib.
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	prf := func(key, data []byte) []byte {
		m := hmac.New(sha256.New, key)
		m.Write(data)
		return m.Sum(nil)
	}
	numBlocks := (keyLen + 31) / 32
	var dk []byte
	for block := 1; block <= numBlocks; block++ {
		var be [4]byte
		binary.BigEndian.PutUint32(be[:], uint32(block))
		u := prf(password, append(append([]byte{}, salt...), be[:]...))
		t := make([]byte, len(u))
		copy(t, u)
		for i := 2; i <= iter; i++ {
			u = prf(password, u)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

// HashPassword produces a salted PBKDF2-SHA256 verifier string ("saltB64:hashB64").
func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk := pbkdf2SHA256([]byte(password), salt, pbkdf2Iterations, 32)
	return base64.StdEncoding.EncodeToString(salt) + ":" + base64.StdEncoding.EncodeToString(dk), nil
}

// VerifyPassword checks a plaintext password against a "saltB64:hashB64" verifier.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, ":")
	if len(parts) != 2 {
		return false
	}
	salt, err1 := base64.StdEncoding.DecodeString(parts[0])
	want, err2 := base64.StdEncoding.DecodeString(parts[1])
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false
	}
	got := pbkdf2SHA256([]byte(password), salt, pbkdf2Iterations, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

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

// EnsureRoomSecret returns or generates a unique 256-bit per-key Relay admission secret.
func (ks *KeyStore) EnsureRoomSecret(keyName string) (string, error) {
	if keyName == "" {
		return "", errors.New("key name required")
	}
	p := filepath.Join(ks.BaseDir, "private", keyName, "room.secret")
	if b, err := os.ReadFile(p); err == nil {
		s := strings.TrimSpace(string(b))
		if len(s) >= 32 {
			return s, nil
		}
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	sec := hex.EncodeToString(raw[:])
	_ = os.MkdirAll(filepath.Dir(p), 0700)
	if err := os.WriteFile(p, []byte(sec), 0600); err != nil {
		return "", err
	}
	return sec, nil
}

// ComputeRoomAdmitTag produces a session-isolated HMAC proof binding a Master/Student to their room without exposing the secret.
func ComputeRoomAdmitTag(roomSecret, roomID string) string {
	if roomSecret == "" || roomID == "" {
		return ""
	}
	m := hmac.New(sha256.New, []byte(roomSecret))
	m.Write([]byte("amuran-room-admit:" + roomID))
	return hex.EncodeToString(m.Sum(nil))
}

// CreateOnboardingDocument builds an onboarding document (.amuranauth / .veyonauth).
func (ks *KeyStore) CreateOnboardingDocument(keyName, relayURL, masterHost string, masterPort int, tailscaleIP, location string, coMasters ...AuthorizedMaster) (*OnboardingDocument, error) {
	return ks.CreateProtectedOnboardingDocument(keyName, relayURL, masterHost, masterPort, tailscaleIP, location, "auto", "", coMasters...)
}

func (ks *KeyStore) CreateProtectedOnboardingDocument(keyName, relayURL, masterHost string, masterPort int, tailscaleIP, location, networkMode, importPassword string, coMasters ...AuthorizedMaster) (*OnboardingDocument, error) {
	return ks.CreateOnboardingDocumentWithOptions(OnboardingOptions{
		KeyName:        keyName,
		RelayURL:       relayURL,
		MasterHost:     masterHost,
		MasterPort:     masterPort,
		TailscaleIP:    tailscaleIP,
		Location:       location,
		NetworkMode:    networkMode,
		ImportPassword: importPassword,
		CoMasters:      coMasters,
	})
}

// CreateOnboardingDocumentWithOptions builds a primary .amuranauth ("amuran-auth-v3") or compatible .veyonauth ("amuran-onboarding-v3") doc.
func (ks *KeyStore) CreateOnboardingDocumentWithOptions(opts OnboardingOptions) (*OnboardingDocument, error) {
	keyName := opts.KeyName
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
	roomSecret, _ := ks.EnsureRoomSecret(keyName)
	masters := []AuthorizedMaster{{
		KeyName:      keyName,
		Role:         "primary_master",
		PublicKeyPEM: string(pubPEM),
		Fingerprint:  fp,
	}}
	for _, cm := range opts.CoMasters {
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
	networkMode := opts.NetworkMode
	if networkMode == "" {
		networkMode = "auto"
	}
	prefTrans := opts.PreferredTransport
	if prefTrans == "" {
		prefTrans = "auto"
	}
	formatName := "amuran-auth-v3"
	if opts.VeyonCompat {
		formatName = "amuran-onboarding-v3"
	}

	doc := &OnboardingDocument{
		Version:            3,
		Format:             formatName,
		KeyName:            keyName,
		Location:           opts.Location,
		NetworkMode:        networkMode,
		PreferredTransport: prefTrans,
		AutoConnect:        true,
		CreatedAt:          time.Now().UTC().Format(time.RFC3339),
	}

	if opts.ImportPassword != "" {
		salt := make([]byte, 16)
		if _, err := rand.Read(salt); err != nil {
			return nil, err
		}
		adminHash, err := HashPassword(opts.ImportPassword)
		if err != nil {
			return nil, err
		}
		secret := onboardingSecretPayload{
			PublicKeyPEM:       string(pubPEM),
			Fingerprint:        fp,
			RoomID:             fp,
			RoomSecret:         roomSecret,
			AuthorizedMasters:  masters,
			RelayURL:           opts.RelayURL,
			MasterHost:         opts.MasterHost,
			MasterPort:         opts.MasterPort,
			TailscaleIP:        opts.TailscaleIP,
			PreferredTransport: prefTrans,
			AdminHashB64:       adminHash,
		}
		rawSecret, _ := json.Marshal(secret)
		aesKey := pbkdf2SHA256([]byte(opts.ImportPassword), salt, pbkdf2Iterations, 32)
		block, _ := aes.NewCipher(aesKey)
		gcm, _ := cipher.NewGCM(block)
		nonce := make([]byte, gcm.NonceSize())
		_, _ = rand.Read(nonce)
		sealed := append(nonce, gcm.Seal(nil, nonce, rawSecret, nil)...)

		doc.PasswordProtected = true
		doc.SaltB64 = base64.StdEncoding.EncodeToString(salt)
		doc.EncryptedPayload = base64.StdEncoding.EncodeToString(sealed)
		doc.AdminHashB64 = adminHash
		return doc, nil
	}

	doc.PublicKeyPEM = string(pubPEM)
	doc.Fingerprint = fp
	doc.RoomID = fp
	doc.RoomSecret = roomSecret
	doc.AuthorizedMasters = masters
	doc.RelayURL = opts.RelayURL
	doc.MasterHost = opts.MasterHost
	doc.MasterPort = opts.MasterPort
	doc.TailscaleIP = opts.TailscaleIP
	return doc, nil
}

// ParseOnboardingDocument decodes an unprotected .veyonauth file (returns ErrPasswordRequired if protected).
func ParseOnboardingDocument(data []byte) (*OnboardingDocument, error) {
	return ParseOnboardingDocumentWithPassword(data, "")
}

// ParseOnboardingDocumentWithPassword decrypts & validates .amuranauth, .veyonauth, v2.1-v3.1 docs, or raw RSA public PEM.
func ParseOnboardingDocumentWithPassword(data []byte, password string) (*OnboardingDocument, error) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(string(data), "\xef\xbb\xbf"))
	if strings.Contains(trimmed, "-----BEGIN") && strings.Contains(trimmed, "PUBLIC KEY") && !strings.HasPrefix(trimmed, "{") {
		pub, err := ParsePublicKeyPEM([]byte(trimmed))
		if err != nil {
			return nil, fmt.Errorf("invalid PEM key: %w", err)
		}
		fp := PublicKeyFingerprint(pub)
		normPEM, _ := EncodePublicKeyPEM(pub)
		return &OnboardingDocument{
			Version:     2,
			Format:      "veyon-pem-compat",
			KeyName:     "imported",
			NetworkMode: "auto",
			AutoConnect: true,
			PublicKeyPEM: string(normPEM),
			Fingerprint: fp,
			RoomID:      fp,
			AuthorizedMasters: []AuthorizedMaster{{
				KeyName:      "imported",
				Role:         "primary_master",
				PublicKeyPEM: string(normPEM),
				Fingerprint:  fp,
			}},
		}, nil
	}
	var doc OnboardingDocument
	if err := json.Unmarshal([]byte(trimmed), &doc); err != nil {
		return nil, fmt.Errorf("invalid onboarding document: %w", err)
	}
	if doc.NetworkMode == "" {
		doc.NetworkMode = "auto"
	}
	if doc.PasswordProtected {
		if password == "" {
			return &doc, ErrPasswordRequired
		}
		salt, err1 := base64.StdEncoding.DecodeString(doc.SaltB64)
		sealed, err2 := base64.StdEncoding.DecodeString(doc.EncryptedPayload)
		if err1 != nil || err2 != nil || len(sealed) < 16 {
			return nil, errors.New("corrupted encrypted onboarding payload")
		}
		aesKey := pbkdf2SHA256([]byte(password), salt, pbkdf2Iterations, 32)
		block, err := aes.NewCipher(aesKey)
		if err != nil {
			return nil, err
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return nil, err
		}
		ns := gcm.NonceSize()
		if len(sealed) < ns {
			return nil, errors.New("invalid encrypted onboarding nonce")
		}
		plain, err := gcm.Open(nil, sealed[:ns], sealed[ns:], nil)
		if err != nil {
			return nil, ErrWrongPassword
		}
		var sec onboardingSecretPayload
		if err := json.Unmarshal(plain, &sec); err != nil {
			return nil, err
		}
		doc.PublicKeyPEM = sec.PublicKeyPEM
		doc.Fingerprint = sec.Fingerprint
		doc.RoomID = sec.RoomID
		doc.RoomSecret = sec.RoomSecret
		doc.AuthorizedMasters = sec.AuthorizedMasters
		doc.RelayURL = sec.RelayURL
		doc.MasterHost = sec.MasterHost
		doc.MasterPort = sec.MasterPort
		doc.TailscaleIP = sec.TailscaleIP
		if sec.PreferredTransport != "" {
			doc.PreferredTransport = sec.PreferredTransport
		}
		if sec.AdminHashB64 != "" {
			doc.AdminHashB64 = sec.AdminHashB64
		}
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

func sealJSONWithPassword(v interface{}, password string) (string, string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", "", err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return "", "", err
	}
	aesKey := pbkdf2SHA256([]byte(password), salt, pbkdf2Iterations, 32)
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return "", "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", "", err
	}
	sealed := append(nonce, gcm.Seal(nil, nonce, raw, nil)...)
	return base64.StdEncoding.EncodeToString(salt), base64.StdEncoding.EncodeToString(sealed), nil
}

func openJSONWithPassword(saltB64, encryptedB64, password string, out interface{}) error {
	salt, err1 := base64.StdEncoding.DecodeString(saltB64)
	sealed, err2 := base64.StdEncoding.DecodeString(encryptedB64)
	if err1 != nil || err2 != nil || len(sealed) < 16 {
		return errors.New("corrupted encrypted payload")
	}
	aesKey := pbkdf2SHA256([]byte(password), salt, pbkdf2Iterations, 32)
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	ns := gcm.NonceSize()
	if len(sealed) < ns {
		return errors.New("invalid encrypted nonce")
	}
	plain, err := gcm.Open(nil, sealed[:ns], sealed[ns:], nil)
	if err != nil {
		return ErrWrongPassword
	}
	return json.Unmarshal(plain, out)
}

// CreateMasterBundleDocument exports a Master private key + RoomSecret bundle (.amuranmaster) for Android View-Only pairing.
func (ks *KeyStore) CreateMasterBundleDocument(opts MasterBundleOptions) (*MasterBundleDocument, error) {
	if opts.KeyName == "" {
		return nil, errors.New("key_name is required")
	}
	priv, err := ks.LoadPrivateKey(opts.KeyName)
	if err != nil {
		return nil, fmt.Errorf("private key %q not found: %w", opts.KeyName, err)
	}
	privPEM, err := EncodePrivateKeyPEM(priv)
	if err != nil {
		return nil, err
	}
	pubPEM, err := EncodePublicKeyPEM(&priv.PublicKey)
	if err != nil {
		return nil, err
	}
	fp := PublicKeyFingerprint(&priv.PublicKey)
	roomSecret, err := ks.EnsureRoomSecret(opts.KeyName)
	if err != nil {
		return nil, err
	}

	doc := &MasterBundleDocument{
		Version:   1,
		Format:    "amuran-master-v1",
		Role:      "view_only_master",
		KeyName:   opts.KeyName,
		Location:  opts.Location,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}

	if opts.Password != "" {
		sec := masterBundleSecretPayload{
			PrivateKeyPEM: string(privPEM),
			PublicKeyPEM:  string(pubPEM),
			Fingerprint:   fp,
			RoomID:        fp,
			RoomSecret:    roomSecret,
			RelayURL:      opts.RelayURL,
			MasterHost:    opts.MasterHost,
			TailscaleIP:   opts.TailscaleIP,
		}
		saltB64, encB64, err := sealJSONWithPassword(sec, opts.Password)
		if err != nil {
			return nil, err
		}
		doc.PasswordProtected = true
		doc.SaltB64 = saltB64
		doc.EncryptedPayload = encB64
		return doc, nil
	}

	doc.PrivateKeyPEM = string(privPEM)
	doc.PublicKeyPEM = string(pubPEM)
	doc.Fingerprint = fp
	doc.RoomID = fp
	doc.RoomSecret = roomSecret
	doc.RelayURL = opts.RelayURL
	doc.MasterHost = opts.MasterHost
	doc.TailscaleIP = opts.TailscaleIP
	return doc, nil
}

// ParseMasterBundleDocument decodes an unprotected .amuranmaster bundle (returns ErrPasswordRequired if protected).
func ParseMasterBundleDocument(data []byte) (*MasterBundleDocument, error) {
	return ParseMasterBundleDocumentWithPassword(data, "")
}

// ParseMasterBundleDocumentWithPassword decrypts and validates an .amuranmaster bundle.
func ParseMasterBundleDocumentWithPassword(data []byte, password string) (*MasterBundleDocument, error) {
	var doc MasterBundleDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("invalid master bundle document: %w", err)
	}
	if doc.PasswordProtected {
		if password == "" {
			return &doc, ErrPasswordRequired
		}
		var sec masterBundleSecretPayload
		if err := openJSONWithPassword(doc.SaltB64, doc.EncryptedPayload, password, &sec); err != nil {
			return nil, err
		}
		doc.PrivateKeyPEM = sec.PrivateKeyPEM
		doc.PublicKeyPEM = sec.PublicKeyPEM
		doc.Fingerprint = sec.Fingerprint
		doc.RoomID = sec.RoomID
		doc.RoomSecret = sec.RoomSecret
		doc.RelayURL = sec.RelayURL
		doc.MasterHost = sec.MasterHost
		doc.TailscaleIP = sec.TailscaleIP
	}
	if doc.KeyName == "" || doc.PrivateKeyPEM == "" {
		return nil, errors.New("master bundle missing key_name or private_key_pem")
	}
	priv, err := ParsePrivateKeyPEM([]byte(doc.PrivateKeyPEM))
	if err != nil {
		return nil, fmt.Errorf("invalid private key in master bundle: %w", err)
	}
	if doc.Fingerprint == "" {
		doc.Fingerprint = PublicKeyFingerprint(&priv.PublicKey)
	}
	if doc.RoomID == "" {
		doc.RoomID = doc.Fingerprint
	}
	return &doc, nil
}

func GenerateChallenge() ([]byte, error) {
	buf := make([]byte, VeyonChallengeSize)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func SignChallenge(priv *rsa.PrivateKey, data []byte) (string, error) {
	digest := sha256.Sum256(data)
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

func VerifyChallenge(pub *rsa.PublicKey, data []byte, sigB64 string) error {
	sig, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil {
		return err
	}
	digest := sha256.Sum256(data)
	return rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig)
}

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

func GenerateECDHKey() (*ecdh.PrivateKey, string, error) {
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", err
	}
	return priv, base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes()), nil
}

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

func SealMessage(aead cipher.AEAD, direction byte, seq uint64, plaintext []byte) (string, error) {
	nonce := make([]byte, aead.NonceSize())
	nonce[0] = direction
	binary.BigEndian.PutUint64(nonce[4:], seq)
	ct := aead.Seal(nil, nonce, plaintext, nonce)
	return base64.StdEncoding.EncodeToString(ct), nil
}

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
