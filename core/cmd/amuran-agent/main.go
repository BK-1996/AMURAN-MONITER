package main

import (
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"amuran-monitor/pkg/crypto"
	"amuran-monitor/pkg/protocol"
	"amuran-monitor/pkg/win32"
	"amuran-monitor/pkg/ws"
)

const exitCodeMasterStopped = 42

type AgentConfig struct {
	AgentID            string                    `json:"agent_id"`
	KeyName            string                    `json:"key_name"`
	Fingerprint        string                    `json:"fingerprint"`
	RoomID             string                    `json:"room_id"`
	RoomSecret         string                    `json:"room_secret,omitempty"`
	AuthorizedMasters  []crypto.AuthorizedMaster `json:"authorized_masters"`
	RelayURL           string                    `json:"relay_url"`
	PreferredTransport string                    `json:"preferred_transport,omitempty"`
	Location           string                    `json:"location"`
	ListenAddr         string                    `json:"listen_addr"`
	NetworkMode        string                    `json:"network_mode,omitempty"`
	AdminHashB64       string                    `json:"admin_hash_b64,omitempty"`
	StartupEnabled     bool                      `json:"startup_enabled,omitempty"`
	MasterStopped      bool                      `json:"master_stopped,omitempty"`
	ReadOnly           bool                      `json:"read_only,omitempty"`
	InstallRole        string                    `json:"install_role,omitempty"`
	MonitoringPaused   bool                      `json:"monitoring_paused,omitempty"`
	ContinuousMonitor  bool                      `json:"continuous_monitor,omitempty"`
	AllowRemoteControl bool                      `json:"allow_remote_control,omitempty"`
}

type installRoleDoc struct {
	Role string `json:"role"`
}

func readInstalledRoleFromDisk() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	for _, candidate := range []string{
		filepath.Join(dir, "config", "install-role.json"),
		filepath.Join(filepath.Dir(dir), "config", "install-role.json"),
	} {
		if b, err := os.ReadFile(candidate); err == nil {
			var r installRoleDoc
			if json.Unmarshal(b, &r) == nil {
				if r.Role == "student" || r.Role == "both" || r.Role == "master" {
					return r.Role
				}
			}
		}
	}
	return ""
}

func configPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "agent-config.json"
	}
	return filepath.Join(home, ".amuran-monitor", "agent-config.json")
}

func enrolledKeyPath() string {
	return filepath.Join(filepath.Dir(configPath()), "enrolled-key.amuranauth")
}

func saveEnrolledKeyDoc(cfg AgentConfig) {
	if len(cfg.AuthorizedMasters) == 0 && cfg.KeyName == "" {
		return
	}
	pubPEM := ""
	if len(cfg.AuthorizedMasters) > 0 {
		pubPEM = cfg.AuthorizedMasters[0].PublicKeyPEM
	}
	if pubPEM == "" && cfg.KeyName != "" {
		ks := crypto.NewKeyStore(crypto.DefaultKeyStoreDir())
		if pub, err := ks.LoadPublicKey(cfg.KeyName); err == nil {
			if b, err := crypto.EncodePublicKeyPEM(pub); err == nil {
				pubPEM = string(b)
			}
		}
	}
	if pubPEM == "" {
		return
	}
	doc := crypto.OnboardingDocument{
		Version:            3,
		Format:             "amuran-auth-v3",
		KeyName:            cfg.KeyName,
		Location:           cfg.Location,
		NetworkMode:        cfg.NetworkMode,
		PreferredTransport: cfg.PreferredTransport,
		AutoConnect:        true,
		PasswordProtected:  false,
		PublicKeyPEM:       pubPEM,
		Fingerprint:        cfg.Fingerprint,
		RoomID:             cfg.RoomID,
		RoomSecret:         cfg.RoomSecret,
		AuthorizedMasters:  cfg.AuthorizedMasters,
		RelayURL:           cfg.RelayURL,
		AdminHashB64:       cfg.AdminHashB64,
		CreatedAt:          time.Now().UTC().Format(time.RFC3339),
	}
	p := enrolledKeyPath()
	_ = os.MkdirAll(filepath.Dir(p), 0755)
	if b, err := json.MarshalIndent(doc, "", "  "); err == nil {
		_ = os.WriteFile(p, b, 0600)
	}
}

func loadConfig() AgentConfig {
	cfg := AgentConfig{
		Location:           "Classroom",
		ListenAddr:         ":12100",
		NetworkMode:        "auto",
		ContinuousMonitor:  true,
		AllowRemoteControl: true,
	}
	if b, err := os.ReadFile(configPath()); err == nil {
		// Unmarshal over defaults; explicit bools in JSON overwrite cleanly.
		var rawMap map[string]interface{}
		_ = json.Unmarshal(b, &rawMap)
		_ = json.Unmarshal(b, &cfg)
		if _, hasCM := rawMap["continuous_monitor"]; !hasCM {
			cfg.ContinuousMonitor = true
		}
		if _, hasRC := rawMap["allow_remote_control"]; !hasRC {
			cfg.AllowRemoteControl = true
		}
	}
	if cfg.NetworkMode != "lan_only" {
		cfg.NetworkMode = "auto"
	}
	if diskRole := readInstalledRoleFromDisk(); diskRole != "" {
		cfg.InstallRole = diskRole
	} else if cfg.InstallRole != "both" {
		cfg.InstallRole = "student"
	}
	if cfg.InstallRole != "both" {
		cfg.MonitoringPaused = false
		cfg.ContinuousMonitor = true
		cfg.AllowRemoteControl = !cfg.ReadOnly
	}
	if cfg.AgentID == "" {
		var rnd [6]byte
		_, _ = rand.Read(rnd[:])
		host, _ := os.Hostname()
		if host == "" {
			host = "pc"
		}
		cfg.AgentID = strings.ToLower(host) + "-" + hex.EncodeToString(rnd[:])
	}
	return cfg
}

func saveConfig(cfg AgentConfig) error {
	p := configPath()
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0600)
}

func detectNetwork() (localIP, tailscaleIP, mac string) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1", "", ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP.To4() == nil {
				continue
			}
			ipStr := ipNet.IP.String()
			if ip4 := ipNet.IP.To4(); ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
				if tailscaleIP == "" {
					tailscaleIP = ipStr
				}
				continue
			}
			if localIP == "" {
				localIP = ipStr
				if len(iface.HardwareAddr) > 0 {
					mac = iface.HardwareAddr.String()
				}
			}
		}
	}
	if localIP == "" {
		localIP = "127.0.0.1"
	}
	return
}

type authMasterKey struct {
	KeyName     string
	Role        string
	Fingerprint string
	PubKey      *rsa.PublicKey
}

type pendingAuth struct {
	Challenge    []byte
	ECDHPriv     *ecdh.PrivateKey
	AgentECDHPub string
	ExpiresAt    time.Time
}

type masterSession struct {
	SessionID   string
	MasterID    string
	KeyName     string
	Role        string
	Fingerprint string
	AEAD        cipher.AEAD
	SendSeq     uint64
	RecvSeq     uint64
	HighFPS     bool
	QualityMode string
	QualityRev  uint64
	Conn        *ws.Conn
}

type agentRuntime struct {
	cfg        AgentConfig
	ks         *crypto.KeyStore
	mu         sync.RWMutex
	locked     bool
	demoActive bool
	authKeys   map[string]authMasterKey
	pending    map[string]pendingAuth
	sessions   map[string]*masterSession
	failCount  map[string]int
	lockUntil  map[string]time.Time

	demoMu      sync.Mutex
	demoConns   map[*ws.Conn]bool
	lastDemo    *protocol.DemoFrame
	relayTrig   chan struct{}
	relayConn   *ws.Conn
	permMu      sync.Mutex
	permWaiters map[string]chan protocol.PermissionDecision
	mutexHandle uintptr
	noStartup   bool
	exitOnce    sync.Once
}

func newAgentRuntime(cfg AgentConfig, ks *crypto.KeyStore) *agentRuntime {
	rt := &agentRuntime{
		cfg:         cfg,
		ks:          ks,
		authKeys:    make(map[string]authMasterKey),
		pending:     make(map[string]pendingAuth),
		sessions:    make(map[string]*masterSession),
		failCount:   make(map[string]int),
		lockUntil:   make(map[string]time.Time),
		demoConns:   make(map[*ws.Conn]bool),
		relayTrig:   make(chan struct{}, 4),
		permWaiters: make(map[string]chan protocol.PermissionDecision),
	}
	rt.reloadAuthorizedKeys()
	return rt
}

func (a *agentRuntime) registerStartupIfConfigured() {
	if a.noStartup {
		return
	}
	a.mu.RLock()
	shouldEnable := len(a.authKeys) > 0 && !a.cfg.MasterStopped
	a.mu.RUnlock()
	if !shouldEnable {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmdLine := fmt.Sprintf(`"%s" --watchdog --no-prompt`, exe)
	_ = win32.RemoveStartupRunKey("AMURANAgentGuardian")
	if err := win32.EnableStartupRunKey("AMURANAgent", cmdLine); err == nil {
		_ = win32.EnableKeepAliveTask("AMURANStudentKeepAlive", exe, "--watchdog --no-prompt")
		a.mu.Lock()
		a.cfg.StartupEnabled = true
		cfgCopy := a.cfg
		a.mu.Unlock()
		_ = saveConfig(cfgCopy)
	}
}

func (a *agentRuntime) gracefulMasterStop(reason string) {
	a.exitOnce.Do(func() {
		log.Printf("[amuran-agent] stopping student agent cleanly (%s)", reason)
		a.mu.Lock()
		a.cfg.MasterStopped = true
		a.cfg.StartupEnabled = false
		cfgCopy := a.cfg
		rc := a.relayConn
		a.relayConn = nil
		mh := a.mutexHandle
		a.mutexHandle = 0
		a.mu.Unlock()
		_ = win32.RemoveStartupRunKey("AMURANAgent")
		_ = win32.RemoveStartupRunKey("AMURANAgentGuardian")
		_ = win32.RemoveKeepAliveTask("AMURANStudentKeepAlive")
		_ = saveConfig(cfgCopy)
		if rc != nil {
			_ = rc.Close()
		}
		select {
		case a.relayTrig <- struct{}{}:
		default:
		}
		go func() {
			time.Sleep(250 * time.Millisecond)
			win32.ReleaseMutexHandle(mh)
			os.Exit(exitCodeMasterStopped)
		}()
	})
}

func (a *agentRuntime) applyOnboardingDoc(data []byte, password string) error {
	doc, err := crypto.ParseOnboardingDocumentWithPassword(data, password)
	if err != nil {
		return err
	}
	a.mu.RLock()
	existingHash := a.cfg.AdminHashB64
	hasExistingMaster := len(a.authKeys) > 0 || len(a.cfg.AuthorizedMasters) > 0
	a.mu.RUnlock()
	if !doc.PasswordProtected && hasExistingMaster && existingHash != "" && a.effectiveRole() != "both" {
		if password == "" || !crypto.VerifyPassword(password, existingHash) {
			if password == "" {
				return crypto.ErrPasswordRequired
			}
			return crypto.ErrWrongPassword
		}
	}
	info, err := a.ks.ImportPEM(doc.KeyName, []byte(doc.PublicKeyPEM), true)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg.KeyName = doc.KeyName
	a.cfg.Fingerprint = info.Fingerprint
	a.cfg.RoomID = doc.RoomID
	a.cfg.RoomSecret = doc.RoomSecret
	// Merge newly authorized Master(s) with any previously imported Masters so any imported Master/Android key can monitor.
	mergedMasters := make([]crypto.AuthorizedMaster, 0, len(doc.AuthorizedMasters)+len(a.cfg.AuthorizedMasters))
	seenFP := make(map[string]bool)
	for _, am := range doc.AuthorizedMasters {
		fp := am.Fingerprint
		if fp == "" {
			if pub, perr := crypto.ParsePublicKeyPEM([]byte(am.PublicKeyPEM)); perr == nil {
				fp = crypto.PublicKeyFingerprint(pub)
				am.Fingerprint = fp
			}
		}
		if fp != "" && !seenFP[fp] {
			seenFP[fp] = true
			mergedMasters = append(mergedMasters, am)
		}
	}
	for _, old := range a.cfg.AuthorizedMasters {
		if old.Fingerprint != "" && !seenFP[old.Fingerprint] {
			seenFP[old.Fingerprint] = true
			mergedMasters = append(mergedMasters, old)
		}
	}
	a.cfg.AuthorizedMasters = mergedMasters
	for _, am := range mergedMasters {
		_, _ = a.ks.ImportPEM(am.KeyName, []byte(am.PublicKeyPEM), true)
	}
	if doc.RelayURL != "" {
		a.cfg.RelayURL = doc.RelayURL
	}
	if doc.PreferredTransport != "" {
		a.cfg.PreferredTransport = doc.PreferredTransport
	} else {
		a.cfg.PreferredTransport = "auto"
	}
	if doc.Location != "" {
		a.cfg.Location = doc.Location
	}
	if doc.NetworkMode == "lan_only" {
		a.cfg.NetworkMode = "lan_only"
	} else {
		a.cfg.NetworkMode = "auto"
	}
	if doc.AdminHashB64 != "" {
		a.cfg.AdminHashB64 = doc.AdminHashB64
	} else if password != "" && (a.cfg.AdminHashB64 == "" || !hasExistingMaster) {
		if h, err := crypto.HashPassword(password); err == nil {
			a.cfg.AdminHashB64 = h
		}
	} else if !hasExistingMaster && !doc.PasswordProtected {
		a.cfg.AdminHashB64 = ""
	}
	a.cfg.MasterStopped = false
	cfgCopy := a.cfg
	a.mu.Unlock()
	_ = saveConfig(cfgCopy)
	saveEnrolledKeyDoc(cfgCopy)
	a.reloadAuthorizedKeys()
	a.registerStartupIfConfigured()
	select {
	case a.relayTrig <- struct{}{}:
	default:
	}
	return nil
}

func (a *agentRuntime) reloadAuthorizedKeys() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.authKeys = make(map[string]authMasterKey)
	for _, m := range a.cfg.AuthorizedMasters {
		if pub, err := crypto.ParsePublicKeyPEM([]byte(m.PublicKeyPEM)); err == nil {
			fp := crypto.PublicKeyFingerprint(pub)
			role := m.Role
			if role == "" {
				role = "primary_master"
			}
			a.authKeys[fp] = authMasterKey{
				KeyName:     m.KeyName,
				Role:        role,
				Fingerprint: fp,
				PubKey:      pub,
			}
		}
	}
	if a.cfg.KeyName != "" {
		if pub, err := a.ks.LoadPublicKey(a.cfg.KeyName); err == nil {
			fp := crypto.PublicKeyFingerprint(pub)
			if _, exists := a.authKeys[fp]; !exists {
				a.authKeys[fp] = authMasterKey{
					KeyName:     a.cfg.KeyName,
					Role:        "primary_master",
					Fingerprint: fp,
					PubKey:      pub,
				}
			}
		}
	}
}

func (a *agentRuntime) roomID() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.cfg.RoomID != "" {
		return a.cfg.RoomID
	}
	return a.cfg.Fingerprint
}

func effectiveRoleLocked(installRole string) string {
	if installRole == "both" {
		return "both"
	}
	if readInstalledRoleFromDisk() == "both" {
		return "both"
	}
	return "student"
}

func (a *agentRuntime) effectiveRole() string {
	a.mu.RLock()
	r := a.cfg.InstallRole
	a.mu.RUnlock()
	return effectiveRoleLocked(r)
}

func (a *agentRuntime) isPrivacyPaused() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if effectiveRoleLocked(a.cfg.InstallRole) != "both" {
		return false
	}
	return a.cfg.MonitoringPaused || !a.cfg.ContinuousMonitor
}

func (a *agentRuntime) controlsBlocked() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.cfg.ReadOnly {
		return true
	}
	if effectiveRoleLocked(a.cfg.InstallRole) == "both" && (!a.cfg.AllowRemoteControl || a.cfg.MonitoringPaused || !a.cfg.ContinuousMonitor) {
		return true
	}
	return false
}

func (a *agentRuntime) broadcastHeartbeatToSessions() {
	a.mu.RLock()
	var conns []*ws.Conn
	seen := make(map[*ws.Conn]bool)
	for _, s := range a.sessions {
		if s.Conn != nil && !seen[s.Conn] {
			seen[s.Conn] = true
			conns = append(conns, s.Conn)
		}
	}
	a.mu.RUnlock()
	b, _ := protocol.MakeEnvelope("heartbeat", a.cfg.AgentID, "", a.roomID(), a.info("local"))
	for _, c := range conns {
		_ = c.WriteText(b)
	}
}

func (a *agentRuntime) info(mode string) protocol.AgentInfo {
	host, _ := os.Hostname()
	uname := os.Getenv("USERNAME")
	if uname == "" {
		if u, err := user.Current(); err == nil {
			uname = u.Username
		}
	}
	localIP, tsIP, mac := detectNetwork()
	w, h := win32.ScreenSize()
	a.mu.RLock()
	defer a.mu.RUnlock()
	var active []protocol.ActiveMasterInfo
	for _, s := range a.sessions {
		active = append(active, protocol.ActiveMasterInfo{
			MasterID:    s.MasterID,
			KeyName:     s.KeyName,
			Role:        s.Role,
			Fingerprint: s.Fingerprint,
		})
	}
	effRole := effectiveRoleLocked(a.cfg.InstallRole)
	return protocol.AgentInfo{
		ID:                 a.cfg.AgentID,
		Hostname:           host,
		Username:           uname,
		OS:                 runtime.GOOS,
		Arch:               runtime.GOARCH,
		LocalIP:            localIP,
		TailscaleIP:        tsIP,
		MAC:                mac,
		KeyName:            a.cfg.KeyName,
		KeyFingerprint:     a.cfg.Fingerprint,
		AppVersion:         protocol.CurrentAppVersion,
		Location:           a.cfg.Location,
		ConnectionMode:     mode,
		NetworkMode:        a.cfg.NetworkMode,
		StartupEnabled:     a.cfg.StartupEnabled,
		InstallRole:        effRole,
		MonitoringPaused:   effRole == "both" && (a.cfg.MonitoringPaused || !a.cfg.ContinuousMonitor),
		ContinuousMonitor:  effRole != "both" || a.cfg.ContinuousMonitor,
		AllowRemoteControl: (effRole != "both" && !a.cfg.ReadOnly) || (effRole == "both" && a.cfg.AllowRemoteControl && !a.cfg.ReadOnly),
		ScreenWidth:        w,
		ScreenHeight:    h,
		Locked:          a.locked,
		DemoActive:      a.demoActive,
		E2EEActive:      true,
		ReadOnly:        a.cfg.ReadOnly,
		AuthorizedCount: len(a.authKeys),
		ActiveMasters:   active,
		Online:          true,
		LastSeen:        time.Now().UTC().Format(time.RFC3339),
	}
}

func (a *agentRuntime) handleConn(conn *ws.Conn, mode string) {
	defer func() {
		a.mu.Lock()
		for sid, s := range a.sessions {
			if s.Conn == conn {
				delete(a.sessions, sid)
			}
		}
		a.mu.Unlock()
		_ = conn.Close()
	}()

	room := a.roomID()
	announce := func() {
		b, _ := protocol.MakeEnvelope("register", a.cfg.AgentID, "", room, a.info(mode))
		_ = conn.WriteText(b)
	}
	announce()

	sendChallenge := func(masterID string) {
		if masterID == "" {
			return
		}
		a.mu.Lock()
		if until, ok := a.lockUntil[masterID]; ok && time.Now().Before(until) {
			a.mu.Unlock()
			res, _ := protocol.MakeEnvelope("auth_result", a.cfg.AgentID, masterID, room, protocol.AuthResult{
				OK:      false,
				Message: "rate limited after failed auth attempts",
			})
			_ = conn.WriteText(res)
			return
		}
		a.mu.Unlock()

		ch, err := crypto.GenerateChallenge()
		if err != nil {
			return
		}
		ecdhPriv, ecdhPub, err := crypto.GenerateECDHKey()
		if err != nil {
			return
		}
		var cidBytes [8]byte
		_, _ = rand.Read(cidBytes[:])
		cid := hex.EncodeToString(cidBytes[:])

		a.mu.Lock()
		a.pending[cid] = pendingAuth{
			Challenge:    ch,
			ECDHPriv:     ecdhPriv,
			AgentECDHPub: ecdhPub,
			ExpiresAt:    time.Now().Add(30 * time.Second),
		}
		a.mu.Unlock()

		msg, _ := protocol.MakeEnvelope("auth_challenge", a.cfg.AgentID, masterID, room, protocol.AuthChallenge{
			ChallengeID:  cid,
			KeyName:      a.cfg.KeyName,
			Challenge:    base64.StdEncoding.EncodeToString(ch),
			AgentECDHPub: ecdhPub,
		})
		_ = conn.WriteText(msg)
	}

	stop := make(chan struct{})
	defer close(stop)

	isTailscalePeer := false
	if ra := conn.RemoteAddr(); ra != nil {
		host, _, err := net.SplitHostPort(ra.String())
		if err != nil {
			host = ra.String()
		}
		if ip := net.ParseIP(strings.TrimSpace(host)); ip != nil {
			if ip4 := ip.To4(); ip4 != nil && ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
				isTailscalePeer = true
			}
		}
	}

	var inFlight int32
	var supportsAck int32
	var lastSentMs int64
	var lastAckLatencyMs int64
	var ackBlockedSinceMs int64

	// Per-session E2EE screen streaming, sliding-window backpressure, dirty-frame skip & heartbeat loop
	go func() {
		defer func() { _ = recover() }()
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()
		lastFrame := time.Time{}
		lastBeat := time.Time{}
		lastPing := time.Now()
		lastHash := uint64(0)
		var lastSentAt time.Time
		adaptiveLevel := 0
		fastStreak := 0
		lastQualityRev := uint64(0)

		for {
			select {
			case <-stop:
				return
			case now := <-ticker.C:
				if now.Sub(lastPing) >= 4*time.Second {
					lastPing = now
					if err := conn.WritePing(); err != nil {
						return
					}
				}
				if now.Sub(lastBeat) >= 4*time.Second {
					lastBeat = now
					b, _ := protocol.MakeEnvelope("heartbeat", a.cfg.AgentID, "", room, a.info(mode))
					if err := conn.WriteText(b); err != nil {
						return
					}
				}

				a.mu.RLock()
				var targets []*masterSession
				anyHighFPS := false
				qualityRev := uint64(0)
				for _, s := range a.sessions {
					if s.Conn == conn {
						targets = append(targets, s)
						qualityRev += s.QualityRev
						if s.HighFPS {
							anyHighFPS = true
						}
					}
				}
				a.mu.RUnlock()

				if qualityRev != lastQualityRev {
					lastQualityRev = qualityRev
					lastHash = 0
					lastFrame = time.Time{}
					adaptiveLevel = 0
					fastStreak = 0
					atomic.StoreInt32(&inFlight, 0)
					atomic.StoreInt64(&ackBlockedSinceMs, 0)
				}

				if len(targets) == 0 || a.isPrivacyPaused() {
					lastHash = 0
					continue // FAIL-CLOSED or paused in Both mode
				}

				nowMs := now.UnixMilli()
				prevSentMs := atomic.LoadInt64(&lastSentMs)
				if atomic.LoadInt32(&inFlight) > 0 && prevSentMs > 0 && (nowMs-prevSentMs) > 1500 {
					atomic.StoreInt32(&inFlight, 0)
					atomic.StoreInt64(&ackBlockedSinceMs, 0)
				}

				// Flow-control window: keep max 2 frames in flight so Tailscale/4G TCP never bufferbloats
				if anyHighFPS && atomic.LoadInt32(&supportsAck) == 1 && atomic.LoadInt32(&inFlight) >= 2 {
					blockedAt := atomic.LoadInt64(&ackBlockedSinceMs)
					maxLvl := 3
					if isTailscalePeer || mode != "lan" {
						maxLvl = 4
					}
					if blockedAt == 0 {
						atomic.StoreInt64(&ackBlockedSinceMs, nowMs)
					} else if (nowMs-blockedAt) > 100 && adaptiveLevel < maxLvl {
						adaptiveLevel++
						if (nowMs-blockedAt) > 220 && adaptiveLevel < maxLvl {
							adaptiveLevel++
						}
						fastStreak = 0
						atomic.StoreInt64(&ackBlockedSinceMs, nowMs)
					}
					continue
				}
				atomic.StoreInt64(&ackBlockedSinceMs, 0)

				qualityMode := "auto"
				for _, s := range targets {
					if s.HighFPS && s.QualityMode != "" {
						qualityMode = s.QualityMode
						if qualityMode == "low" {
							break
						}
					}
				}

				interval := 500 * time.Millisecond
				quality := 48
				maxW := 720
				if anyHighFPS {
					switch qualityMode {
					case "high":
						if mode == "lan" && !isTailscalePeer {
							interval, quality, maxW = 33*time.Millisecond, 62, 1280
						} else {
							interval, quality, maxW = 45*time.Millisecond, 56, 1152
						}
					case "medium":
						interval, quality, maxW = 42*time.Millisecond, 45, 854
					case "low":
						interval, quality, maxW = 55*time.Millisecond, 28, 520
					default:
						if mode == "lan" && !isTailscalePeer {
							switch adaptiveLevel {
							case 0:
								interval, quality, maxW = 33*time.Millisecond, 65, 1280
							case 1:
								interval, quality, maxW = 38*time.Millisecond, 56, 1024
							case 2:
								interval, quality, maxW = 48*time.Millisecond, 48, 854
							default:
								interval, quality, maxW = 70*time.Millisecond, 40, 720
							}
						} else {
							// Tailscale (Direct/DERP) & WAN / Mobile smooth adaptive pacing profile
							switch adaptiveLevel {
							case 0:
								interval, quality, maxW = 33*time.Millisecond, 56, 1080
							case 1:
								interval, quality, maxW = 38*time.Millisecond, 48, 854
							case 2:
								interval, quality, maxW = 48*time.Millisecond, 40, 720
							case 3:
								interval, quality, maxW = 60*time.Millisecond, 33, 576
							default:
								interval, quality, maxW = 85*time.Millisecond, 26, 480
							}
						}
					}
				}
				if now.Sub(lastFrame) >= interval {
					lastFrame = now
					forceRefresh := now.Sub(lastSentAt) >= 12*time.Second
					jpegBytes, w, h, newHash, changed, err := win32.CaptureScreenJPEGIfChanged(quality, maxW, lastHash, forceRefresh)
					if err == nil && changed && len(jpegBytes) > 0 {
						lastHash = newHash
						lastSentAt = now
						frameJSON, _ := json.Marshal(protocol.ScreenFrame{
							AgentID:   a.cfg.AgentID,
							Width:     w,
							Height:    h,
							Format:    "jpeg",
							DataB64:   base64.StdEncoding.EncodeToString(jpegBytes),
							Timestamp: nowMs,
						})
						atomic.StoreInt64(&lastSentMs, nowMs)
						if atomic.LoadInt32(&supportsAck) == 1 {
							atomic.AddInt32(&inFlight, 1)
						}
						sendT0 := time.Now()
						for _, s := range targets {
							if err := a.sendEncrypted(s, "frame", frameJSON); err != nil {
								return
							}
						}
						sendDur := time.Since(sendT0)
						ackRtt := atomic.LoadInt64(&lastAckLatencyMs)
						if qualityMode == "auto" {
							maxLvl := 3
							if isTailscalePeer || mode != "lan" {
								maxLvl = 4
							}
							severelyCongested := sendDur > 160*time.Millisecond || ackRtt > 260 || (atomic.LoadInt32(&inFlight) >= 2 && ackRtt > 180)
							congested := sendDur > 100*time.Millisecond || (isTailscalePeer && ackRtt > 150) || (!isTailscalePeer && mode != "lan" && ackRtt > 190) || len(jpegBytes) > 150*1024
							if severelyCongested {
								fastStreak = 0
								adaptiveLevel += 2
								if adaptiveLevel > maxLvl {
									adaptiveLevel = maxLvl
								}
							} else if congested {
								fastStreak = 0
								if adaptiveLevel < maxLvl {
									adaptiveLevel++
								}
							} else if ackRtt > 0 && ackRtt < 75 && sendDur < 35*time.Millisecond && len(jpegBytes) < 75*1024 {
								fastStreak++
								if fastStreak >= 10 && adaptiveLevel > 0 {
									adaptiveLevel--
									fastStreak = 0
								}
							} else {
								fastStreak = 0
							}
						} else {
							fastStreak = 0
						}
					}
				}
			}
		}
	}()

	for {
		_ = conn.SetReadDeadline(time.Now().Add(16 * time.Second))
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var env protocol.Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			continue
		}

		switch env.Type {
		case "frame_ack":
			atomic.StoreInt32(&supportsAck, 1)
			for {
				cur := atomic.LoadInt32(&inFlight)
				if cur <= 0 || atomic.CompareAndSwapInt32(&inFlight, cur, cur-1) {
					break
				}
			}
			var ackP struct {
				TS int64 `json:"ts"`
			}
			if len(env.Payload) > 0 && json.Unmarshal(env.Payload, &ackP) == nil && ackP.TS > 0 {
				rtt := time.Now().UnixMilli() - ackP.TS
				if rtt >= 0 && rtt < 5000 {
					atomic.StoreInt64(&lastAckLatencyMs, rtt)
				}
			}

		case "announce_request":
			announce()

		case "auth_request":
			sendChallenge(env.From)

		case "auth_response":
			var resp protocol.AuthResponse
			if err := json.Unmarshal(env.Payload, &resp); err != nil {
				continue
			}
			a.mu.Lock()
			pend, hasPend := a.pending[resp.ChallengeID]
			delete(a.pending, resp.ChallengeID)
			keyCount := len(a.authKeys)
			mk, keyKnown := a.authKeys[resp.Fingerprint]
			if !keyKnown && resp.KeyName != "" {
				for _, candidate := range a.authKeys {
					if candidate.KeyName == resp.KeyName {
						mk = candidate
						keyKnown = true
						break
					}
				}
			}
			a.mu.Unlock()

			failAuth := func(reason string) {
				a.mu.Lock()
				a.failCount[env.From]++
				if a.failCount[env.From] >= 3 {
					a.lockUntil[env.From] = time.Now().Add(60 * time.Second)
					a.failCount[env.From] = 0
				}
				a.mu.Unlock()
				res, _ := protocol.MakeEnvelope("auth_result", a.cfg.AgentID, env.From, room, protocol.AuthResult{
					ChallengeID: resp.ChallengeID,
					OK:          false,
					Message:     reason,
				})
				_ = conn.WriteText(res)
			}

			if keyCount == 0 {
				failAuth("fail-closed: no authorized master public keys installed")
				continue
			}
			if !hasPend || time.Now().After(pend.ExpiresAt) || len(pend.Challenge) != crypto.VeyonChallengeSize {
				failAuth("expired or missing 128-byte challenge")
				continue
			}
			if !keyKnown {
				failAuth("unrecognized master public key fingerprint")
				continue
			}
			transcript := crypto.BuildAuthTranscript(pend.Challenge, pend.AgentECDHPub, resp.MasterECDHPub, env.From)
			if err := crypto.VerifyChallenge(mk.PubKey, transcript, resp.Signature); err != nil {
				failAuth("RSA-4096 signature verification failed")
				continue
			}
			aead, err := crypto.DeriveAESGCMKey(pend.ECDHPriv, resp.MasterECDHPub, pend.Challenge)
			if err != nil {
				failAuth("ECDH key exchange failed")
				continue
			}

			var sidRaw [16]byte
			_, _ = rand.Read(sidRaw[:])
			sid := hex.EncodeToString(sidRaw[:])

			a.mu.Lock()
			a.failCount[env.From] = 0
			for oldSID, oldSess := range a.sessions {
				if oldSess.MasterID == env.From {
					delete(a.sessions, oldSID)
				}
			}
			a.sessions[sid] = &masterSession{
				SessionID:   sid,
				MasterID:    env.From,
				KeyName:     mk.KeyName,
				Role:        mk.Role,
				Fingerprint: mk.Fingerprint,
				AEAD:        aead,
				Conn:        conn,
			}
			a.mu.Unlock()

			log.Printf("[amuran-agent] authenticated %s (%s, key=%s, E2EE AES-256-GCM)", env.From, mk.Role, mk.KeyName)
			res, _ := protocol.MakeEnvelope("auth_result", a.cfg.AgentID, env.From, room, protocol.AuthResult{
				ChallengeID: resp.ChallengeID,
				OK:          true,
				Role:        mk.Role,
				SessionID:   sid,
			})
			_ = conn.WriteText(res)
			announce()

		case "encrypted":
			var pkt protocol.EncryptedPacket
			if err := json.Unmarshal(env.Payload, &pkt); err != nil {
				continue
			}
			a.mu.Lock()
			sess, ok := a.sessions[pkt.SessionID]
			if !ok || sess.Conn != conn {
				hasLiveOnConn := false
				for _, ls := range a.sessions {
					if ls.MasterID == env.From && ls.Conn == conn {
						hasLiveOnConn = true
						break
					}
				}
				a.mu.Unlock()
				// Trigger fresh challenge ONLY if Master has no active session on this connection
				if !hasLiveOnConn {
					sendChallenge(env.From)
				}
				continue
			}
			if pkt.Seq <= sess.RecvSeq {
				a.mu.Unlock()
				continue
			}
			plain, err := crypto.OpenMessage(sess.AEAD, 1, pkt.Seq, pkt.CiphertextB64)
			if err != nil {
				a.mu.Unlock()
				continue
			}
			sess.RecvSeq = pkt.Seq
			a.mu.Unlock()

			switch pkt.InnerType {
			case "feature":
				var cmd protocol.FeatureCommand
				if err := json.Unmarshal(plain, &cmd); err == nil {
					a.executeFeature(sess, cmd)
				}
			case "input":
				if a.controlsBlocked() {
					continue
				}
				var ev protocol.InputEvent
				if err := json.Unmarshal(plain, &ev); err == nil {
					handleInput(ev)
				}
			case "demo_frame":
				var df protocol.DemoFrame
				if err := json.Unmarshal(plain, &df); err == nil {
					a.broadcastDemoFrame(&df)
				}
			}
		}
	}
}

func (a *agentRuntime) broadcastDemoFrame(df *protocol.DemoFrame) {
	b, _ := json.Marshal(map[string]interface{}{"type": "demo_frame", "payload": df})
	a.demoMu.Lock()
	a.lastDemo = df
	var dead []*ws.Conn
	for c := range a.demoConns {
		if err := c.WriteText(b); err != nil {
			dead = append(dead, c)
		}
	}
	for _, c := range dead {
		delete(a.demoConns, c)
		_ = c.Close()
	}
	a.demoMu.Unlock()
}

func (a *agentRuntime) sendEncrypted(s *masterSession, innerType string, plaintext []byte) error {
	a.mu.Lock()
	s.SendSeq++
	seq := s.SendSeq
	a.mu.Unlock()
	ct, err := crypto.SealMessage(s.AEAD, 2, seq, plaintext)
	if err != nil {
		return err
	}
	b, _ := protocol.MakeEnvelope("encrypted", a.cfg.AgentID, s.MasterID, a.roomID(), protocol.EncryptedPacket{
		SessionID:     s.SessionID,
		Seq:           seq,
		InnerType:     innerType,
		CiphertextB64: ct,
	})
	return s.Conn.WriteText(b)
}

var blockedUploadExts = map[string]bool{
	".exe": true, ".bat": true, ".cmd": true, ".ps1": true,
	".vbs": true, ".js": true, ".scr": true, ".msi": true,
	".dll": true, ".com": true, ".hta": true, ".reg": true,
}

func (a *agentRuntime) resolvePermission(dec protocol.PermissionDecision) {
	a.permMu.Lock()
	ch, ok := a.permWaiters[dec.RequestID]
	if ok {
		delete(a.permWaiters, dec.RequestID)
	}
	a.permMu.Unlock()
	if ok {
		select {
		case ch <- dec:
		default:
		}
	}
}

func (a *agentRuntime) requestMasterPermission(action, reason, password string) (approved bool, offline bool, hasPassword bool, allowPasswordFallback bool, via string, msg string) {
	a.mu.RLock()
	hasKeys := len(a.authKeys) > 0
	adminHash := a.cfg.AdminHashB64
	agentID := a.cfg.AgentID
	var targets []*masterSession
	for _, s := range a.sessions {
		targets = append(targets, s)
	}
	a.mu.RUnlock()

	hasPassword = adminHash != ""
	if !hasKeys && !hasPassword {
		return true, false, false, false, "unmanaged", "no master keys configured"
	}

	if password != "" {
		if hasPassword && crypto.VerifyPassword(password, adminHash) {
			a.gracefulMasterStop("authorized via master password (" + action + ")")
			return true, false, true, true, "master_password", "Authorized via Master Password"
		}
		return false, len(targets) == 0, hasPassword, hasPassword, "", "Invalid Master Import/Admin password"
	}

	if len(targets) == 0 {
		if !hasPassword {
			return false, true, false, false, "", "Master is offline and no Master Password is set on this key. Connect your PC or Android Master app to approve " + action + "."
		}
		return false, true, true, true, "", "Master is offline. Enter the Master Password to authorize " + action
	}

	var rawID [8]byte
	_, _ = rand.Read(rawID[:])
	reqID := hex.EncodeToString(rawID[:])

	inf := a.info("active")
	reqPayload, _ := json.Marshal(protocol.PermissionRequest{
		RequestID: reqID,
		AgentID:   agentID,
		Hostname:  inf.Hostname,
		Username:  inf.Username,
		Action:    action,
		Reason:    reason,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	})

	waitCh := make(chan protocol.PermissionDecision, 1)
	a.permMu.Lock()
	a.permWaiters[reqID] = waitCh
	a.permMu.Unlock()
	defer func() {
		a.permMu.Lock()
		delete(a.permWaiters, reqID)
		a.permMu.Unlock()
	}()

	sentCount := 0
	for _, s := range targets {
		if err := a.sendEncrypted(s, "permission_request", reqPayload); err == nil {
			sentCount++
		}
	}
	if sentCount == 0 {
		if !hasPassword {
			return false, true, false, false, "", "Master connection lost and no Master Password is set on this key. Reconnect your PC or Android Master app to approve " + action + "."
		}
		return false, true, true, true, "", "Master is unreachable. Enter the Master Password to authorize " + action
	}

	select {
	case dec := <-waitCh:
		if dec.Approved {
			r := dec.Reason
			if r == "" {
				r = "Approved by connected Master"
			}
			a.gracefulMasterStop("approved by live Master (" + action + ")")
			return true, false, hasPassword, hasPassword, "live_master", r
		}
		r := dec.Reason
		if r == "" {
			r = "Master denied request"
		}
		return false, false, hasPassword, false, "", r
	case <-time.After(45 * time.Second):
		return false, false, hasPassword, hasPassword, "", "Timed out waiting 45s for Master approval"
	}
}

func (a *agentRuntime) executeFeature(s *masterSession, cmd protocol.FeatureCommand) {
	switch cmd.FeatureUID {
	case protocol.FeatureRemoteView, protocol.FeatureRemoteControl:
		a.mu.Lock()
		s.HighFPS = (cmd.Action == "start")
		if cmd.Action == "start" && cmd.Arguments != nil {
			if qm, ok := cmd.Arguments["quality_mode"].(string); ok {
				qm = strings.ToLower(strings.TrimSpace(qm))
				switch qm {
				case "auto", "high", "medium", "low":
					s.QualityMode = qm
				}
			}
		}
		s.QualityRev++
		a.mu.Unlock()

	case protocol.FeatureScreenLock:
		if cmd.Action == "start" {
			_ = win32.LockScreen()
			a.mu.Lock()
			a.locked = true
			a.mu.Unlock()
		} else {
			a.mu.Lock()
			a.locked = false
			a.mu.Unlock()
		}

	case protocol.FeatureDemo, protocol.FeatureShareOwnScreenFullScreen, protocol.FeatureShareOwnScreenWindow:
		active := (cmd.Action == "start")
		a.mu.Lock()
		wasActive := a.demoActive
		a.demoActive = active
		a.mu.Unlock()
		if active && !wasActive {
			port := listenPort(a.cfg.ListenAddr)
			_ = win32.OpenURL(fmt.Sprintf("http://127.0.0.1:%d/demo", port))
		} else if !active {
			b, _ := json.Marshal(map[string]interface{}{"type": "demo_end"})
			a.demoMu.Lock()
			a.lastDemo = nil
			for c := range a.demoConns {
				_ = c.WriteText(b)
			}
			a.demoMu.Unlock()
		}

	case protocol.FeatureTextMessage:
		if msg, ok := cmd.Arguments["message"].(string); ok && msg != "" {
			win32.ShowTextMessage("AMURAN Monitor ("+s.KeyName+")", msg)
		}

	case protocol.FeatureIdentifyUser:
		info := a.info("local")
		win32.ShowTextMessage("AMURAN Monitor — Identify User", fmt.Sprintf("PC: %s\nUser: %s\nLocation: %s", info.Hostname, info.Username, info.Location))

	case protocol.FeatureStartApp:
		if a.controlsBlocked() {
			return
		}
		if appCmd, ok := cmd.Arguments["command"].(string); ok && appCmd != "" {
			log.Printf("[audit] StartApp by %s (%s): %s", s.MasterID, s.Role, appCmd)
			_ = win32.StartApp(appCmd)
		}

	case protocol.FeatureOpenWebsite:
		if urlStr, ok := cmd.Arguments["url"].(string); ok && (strings.HasPrefix(urlStr, "https://") || strings.HasPrefix(urlStr, "http://")) {
			_ = win32.OpenURL(urlStr)
		}

	case protocol.FeatureDistributeFiles:
		fname, _ := cmd.Arguments["filename"].(string)
		dataB64, _ := cmd.Arguments["data_b64"].(string)
		if fname != "" && dataB64 != "" {
			safeName := filepath.Base(fname)
			ext := strings.ToLower(filepath.Ext(safeName))
			if blockedUploadExts[ext] {
				log.Printf("[security] blocked executable file drop %q from %s", safeName, s.MasterID)
				return
			}
			if raw, err := base64.StdEncoding.DecodeString(dataB64); err == nil && len(raw) <= 25*1024*1024 {
				home, _ := os.UserHomeDir()
				dir := filepath.Join(home, "Desktop", "AMURAN_Files")
				_ = os.MkdirAll(dir, 0755)
				_ = os.WriteFile(filepath.Join(dir, safeName), raw, 0644)
			}
		}

	case protocol.FeatureFileCollect:
		home, _ := os.UserHomeDir()
		dir := filepath.Join(home, "Desktop", "AMURAN_Files")
		reqName, _ := cmd.Arguments["filename"].(string)
		var targetPath string
		if reqName != "" {
			targetPath = filepath.Join(dir, filepath.Base(reqName))
		} else if entries, err := os.ReadDir(dir); err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					targetPath = filepath.Join(dir, e.Name())
					break
				}
			}
		}
		if targetPath != "" {
			if raw, err := os.ReadFile(targetPath); err == nil && len(raw) <= 25*1024*1024 {
				b, _ := json.Marshal(protocol.CollectedFile{
					AgentID:  a.cfg.AgentID,
					Filename: filepath.Base(targetPath),
					DataB64:  base64.StdEncoding.EncodeToString(raw),
					Size:     len(raw),
				})
				a.sendEncrypted(s, "collected_file", b)
			}
		}

	case protocol.FeatureScreenshot:
		if a.isPrivacyPaused() {
			return
		}
		if jpegBytes, w, h, err := win32.CaptureScreenJPEG(90); err == nil {
			b, _ := json.Marshal(protocol.ScreenFrame{
				AgentID:   a.cfg.AgentID,
				Width:     w,
				Height:    h,
				Format:    "jpeg",
				DataB64:   base64.StdEncoding.EncodeToString(jpegBytes),
				Timestamp: time.Now().UnixMilli(),
			})
			a.sendEncrypted(s, "screenshot", b)
		}

	case protocol.FeaturePowerDown, protocol.FeaturePowerDownNow:
		if !a.controlsBlocked() {
			_ = win32.PowerDown()
		}

	case protocol.FeatureReboot:
		if !a.controlsBlocked() {
			_ = win32.Reboot()
		}

	case protocol.FeatureUserLogoff:
		if !a.controlsBlocked() {
			_ = win32.Logoff()
		}

	case protocol.FeatureStopAgent:
		log.Printf("[audit] StopAgent commanded by %s (%s)", s.MasterID, s.Role)
		a.gracefulMasterStop("remote Master stop command by " + s.KeyName)

	case protocol.FeatureUnpairMaster:
		log.Printf("[audit] UnpairMaster commanded by %s (%s fp=%s)", s.MasterID, s.Role, s.Fingerprint)
		a.mu.Lock()
		kept := make([]crypto.AuthorizedMaster, 0, len(a.cfg.AuthorizedMasters))
		for _, am := range a.cfg.AuthorizedMasters {
			if am.Fingerprint != s.Fingerprint {
				kept = append(kept, am)
			}
		}
		a.cfg.AuthorizedMasters = kept
		if len(kept) == 0 {
			a.cfg.KeyName = ""
			a.cfg.Fingerprint = ""
			a.cfg.RoomID = ""
			a.cfg.RoomSecret = ""
			a.cfg.AdminHashB64 = ""
			a.cfg.StartupEnabled = false
		}
		for sid, sess := range a.sessions {
			if sess.Fingerprint == s.Fingerprint {
				delete(a.sessions, sid)
			}
		}
		rc := a.relayConn
		cfgCopy := a.cfg
		a.mu.Unlock()
		_ = saveConfig(cfgCopy)
		a.reloadAuthorizedKeys()
		if len(kept) == 0 {
			_ = os.Remove(enrolledKeyPath())
			_ = win32.RemoveStartupRunKey("AMURANAgent")
			_ = win32.RemoveStartupRunKey("AMURANAgentGuardian")
			_ = win32.RemoveKeepAliveTask("AMURANStudentKeepAlive")
			if rc != nil {
				_ = rc.Close()
			}
		} else {
			saveEnrolledKeyDoc(cfgCopy)
		}
		a.broadcastHeartbeatToSessions()

	case protocol.FeatureSwitchNetworkMode:
		mode, _ := cmd.Arguments["mode"].(string)
		if mode != "lan_only" {
			mode = "auto"
		}
		a.mu.Lock()
		a.cfg.NetworkMode = mode
		cfgCopy := a.cfg
		rc := a.relayConn
		a.mu.Unlock()
		_ = saveConfig(cfgCopy)
		saveEnrolledKeyDoc(cfgCopy)
		log.Printf("[amuran-agent] switched network_mode=%s by %s", mode, s.KeyName)
		if mode == "lan_only" && rc != nil {
			_ = rc.Close()
		}
		select {
		case a.relayTrig <- struct{}{}:
		default:
		}
		infoBytes, _ := protocol.MakeEnvelope("heartbeat", a.cfg.AgentID, "", a.roomID(), a.info("local"))
		_ = s.Conn.WriteText(infoBytes)

	case protocol.FeatureApprovePermission:
		reqID, _ := cmd.Arguments["request_id"].(string)
		approved, _ := cmd.Arguments["approved"].(bool)
		reason, _ := cmd.Arguments["reason"].(string)
		a.resolvePermission(protocol.PermissionDecision{
			RequestID: reqID,
			Approved:  approved,
			Reason:    reason,
		})
	}
}

func handleInput(ev protocol.InputEvent) {
	switch ev.Kind {
	case "mouse_move":
		win32.MoveMouseNorm(ev.X, ev.Y)
	case "mouse_down":
		win32.MouseButtonNorm(ev.X, ev.Y, ev.Button, true)
	case "mouse_up":
		win32.MouseButtonNorm(ev.X, ev.Y, ev.Button, false)
	case "mouse_wheel":
		win32.MouseWheel(ev.Delta)
	case "key_down":
		win32.KeyEvent(ev.KeyCode, true)
	case "key_up":
		win32.KeyEvent(ev.KeyCode, false)
	case "text":
		win32.TypeText(ev.Text)
	case "key_combo":
		win32.SendKeyCombo(ev.Combo)
	}
}

func listenPort(addr string) int {
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return 12100
	}
	p, err := strconv.Atoi(portStr)
	if err != nil || p <= 0 {
		return 12100
	}
	return p
}

func autoFindOnboardingNearby() string {
	dirs := []string{"."}
	if self, err := os.Executable(); err == nil {
		dirs = append([]string{filepath.Dir(self)}, dirs...)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dirs = append(dirs, filepath.Join(home, "Desktop"), filepath.Join(home, "Downloads"))
	}
	for _, pat := range []string{"*.amuranauth", "*.veyonauth"} {
		for _, d := range dirs {
			matches, _ := filepath.Glob(filepath.Join(d, pat))
			if len(matches) > 0 {
				return matches[0]
			}
		}
	}
	return ""
}

func startLANDiscoveryResponder(rt *agentRuntime) {
	pc, err := net.ListenPacket("udp4", ":12101")
	if err != nil {
		return
	}
	go func() {
		defer pc.Close()
		buf := make([]byte, 512)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if strings.TrimSpace(string(buf[:n])) == "AMURAN_DISCOVER" {
				inf := rt.info("lan")
				beacon, _ := json.Marshal(protocol.DiscoveryBeacon{
					Product:     "AMURAN Monitor Agent",
					AgentID:     inf.ID,
					Hostname:    inf.Hostname,
					Username:    inf.Username,
					Location:    inf.Location,
					Fingerprint: inf.KeyFingerprint,
					Port:        listenPort(rt.cfg.ListenAddr),
					MAC:         inf.MAC,
				})
				_, _ = pc.WriteTo(beacon, addr)
			}
		}
	}()
}

const svgBrandFavicon = `data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E%3Crect width='32' height='32' rx='8' fill='%23050807' stroke='%2310B981' stroke-width='2'/%3E%3Crect x='6' y='8' width='20' height='13' rx='2' fill='none' stroke='%2310B981' stroke-width='2'/%3E%3Ccircle cx='16' cy='14.5' r='3' fill='%2310B981'/%3E%3Cpath d='M12 24h8' stroke='%2310B981' stroke-width='2' stroke-linecap='round'/%3E%3C/svg%3E`

// Strict Student-Only UI: ONLY shows key import + approved Tailscale permission + read-only connection indicator.
const studentOnlyStatusHTML = `<!DOCTYPE html>
<html><head><meta charset="utf-8"><title>AMURAN Monitor — Student Onboarding</title>
<link rel="icon" href="` + svgBrandFavicon + `">
<style>
body{background:#050807;color:#ECFDF5;font-family:Segoe UI,sans-serif;margin:0;padding:30px;}
.box{max-width:520px;margin:20px auto;background:#0B110E;border:1px solid #1B2B23;border-radius:12px;padding:24px;box-shadow:0 12px 32px rgba(0,0,0,0.45);}
.brand{display:flex;align-items:center;gap:12px;margin-bottom:8px;}
.logo{width:38px;height:38px;border-radius:9px;background:rgba(16,185,129,0.12);border:1px solid rgba(16,185,129,0.4);display:flex;align-items:center;justify-content:center;color:#10B981;flex-shrink:0;}
h2{margin:0;color:#ECFDF5;font-size:17px;} p{color:#7F9F8E;font-size:13px;line-height:1.5;}
.stat{padding:12px;background:#101915;border:1px solid #1B2B23;border-radius:8px;margin:14px 0;font-size:13px;display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;}
.tsbox{display:none;padding:12px;background:rgba(16,185,129,0.08);border:1px solid #10B981;border-radius:8px;margin-top:14px;font-size:13px;}
.pill{display:inline-flex;align-items:center;gap:5px;padding:3px 9px;border-radius:999px;font-size:11px;font-weight:700;background:rgba(16,185,129,0.16);color:#34D399;border:1px solid rgba(16,185,129,0.35);}
input,button{padding:9px 12px;border-radius:6px;border:1px solid #1B2B23;background:#050807;color:#ECFDF5;margin-top:8px;font-size:13px;}
button{background:#10B981;color:#04120C;font-weight:700;cursor:pointer;border:none;display:inline-flex;align-items:center;gap:6px;}
button:hover{background:#22C55E;}
.ic{width:15px;height:15px;stroke:currentColor;fill:none;stroke-width:2;stroke-linecap:round;stroke-linejoin:round;}
.pw-wrap{position:relative;display:inline-flex;align-items:center;}
.pw-eye{position:absolute;right:6px;top:11px;background:transparent;color:#7F9F8E;padding:4px;margin:0;}
.pw-eye:hover{background:transparent;color:#ECFDF5;}
a{color:#34D399;}
</style></head><body><div class="box">
<div class="brand">
  <div class="logo"><svg style="width:22px;height:22px;stroke:currentColor;fill:none;stroke-width:2;" viewBox="0 0 24 24"><rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/><circle cx="12" cy="10" r="2.5"/></svg></div>
  <div><h2>AMURAN Monitor — Student PC</h2><div style="font-size:11.5px;color:#7F9F8E;">Protected Classroom Endpoint · RSA-4096 + E2EE · Developer: BK</div></div>
</div>
<div id="info" class="stat">Checking status...</div>
<h3 style="margin-bottom:6px;font-size:14px;display:flex;align-items:center;gap:6px;"><svg class="ic" style="color:#10B981;" viewBox="0 0 24 24"><path d="M21 2l-2 2m-7.61 7.61a5.5 5.5 0 1 1-7.778 7.778 5.5 5.5 0 0 1 7.777-7.777z"/></svg>Import Master Key File (.amuranauth / .veyonauth)</h3>
<p style="margin-top:0;">Select the <code>.amuranauth</code> (or <code>.veyonauth</code>) file from your teacher and enter the Import Password.</p>
<input type="file" id="doc" accept=".amuranauth,.veyonauth,.json" style="width:100%;box-sizing:border-box;" /><br>
<div style="display:flex;gap:8px;flex-wrap:wrap;align-items:center;">
  <div class="pw-wrap"><input type="password" id="pw" placeholder="Import Password" style="width:240px;padding-right:32px;" /><button class="pw-eye" type="button" onclick="var e=document.getElementById('pw');e.type=e.type==='password'?'text':'password'" title="Show/Hide Password"><svg class="ic" viewBox="0 0 24 24"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg></button></div>
  <button onclick="imp()"><svg class="ic" viewBox="0 0 24 24"><polyline points="20 6 9 17 4 12"/></svg>Import &amp; Connect</button>
</div>
<p id="msg" style="min-height:18px;color:#34D399;"></p>
<div id="tsBox" class="tsbox">
  <b>Cross-ISP Setup Permission (Tailscale)</b>
  <p style="margin:6px 0 8px;">Your teacher configured Tailscale for cross-network monitoring. Download/connect Tailscale on this Student PC?</p>
  <button onclick="setupTailscale()"><svg class="ic" viewBox="0 0 24 24"><rect x="2" y="2" width="8" height="8" rx="2"/><rect x="14" y="2" width="8" height="8" rx="2"/><rect x="8" y="14" width="8" height="8" rx="2"/></svg>Allow &amp; Setup Tailscale</button>
  <p id="tsMsg" style="margin:6px 0 0;"></p>
</div>
<script>
async function load(){
  try{
    const r=await fetch('/health');const d=await r.json();
    const ok=(d.authorized_count>0);
    const active=(d.active_masters?d.active_masters.length:0);
    document.getElementById('info').innerHTML=
      '<span><b>PC:</b> '+d.hostname+(d.key_name?' · <b>Room Key:</b> '+d.key_name:'')+'</span><span class="pill">'+(ok?(active>0?'Monitored by Master':'Key Installed · Auto-Connecting'):'Awaiting Master Key')+'</span>';
  }catch(_){}
}
async function imp(){
  const f=document.getElementById('doc').files[0];if(!f)return;
  const txt=await f.text();const pw=document.getElementById('pw').value||'';
  const r=await fetch('/import',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({doc:txt,password:pw})});
  const d=await r.json();
  const el=document.getElementById('msg');
  el.style.color=d.ok?'#34D399':'#FCA5A5';
  el.textContent=d.ok?'Connected! Automatic startup is active.':('Error: '+d.error);
  if(d.ok && d.needs_tailscale_permission){document.getElementById('tsBox').style.display='block';}
  load();
}
async function setupTailscale(){
  const m=document.getElementById('tsMsg');
  m.textContent='Installing/connecting Tailscale (permission granted)...';
  const r=await fetch('/setup-tailscale',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({confirm_permission:true})});
  const d=await r.json();
  if(d.ok && d.login_url && !d.ip){
    m.innerHTML='Sign in once to authorize this PC: <a href="'+d.login_url+'" target="_blank">Open Tailscale Login</a>';
  } else if(d.ok){
    m.textContent='Tailscale connected ('+(d.ip||'ready')+'). Relay linking automatically!';
  } else {
    m.style.color='#FCA5A5';
    m.textContent='Setup error: '+(d.error||'failed');
  }
  load();
}
load();setInterval(load,4000);
</script></div></body></html>`

// Both-Mode UI: Master PC that also acts as a monitored endpoint can control parent Master consent & privacy.
const bothModeAgentHTML = `<!DOCTYPE html>
<html><head><meta charset="utf-8"><title>AMURAN Monitor — Dual Role Student Settings</title>
<link rel="icon" href="` + svgBrandFavicon + `">
<style>
body{background:#050807;color:#ECFDF5;font-family:Segoe UI,sans-serif;margin:0;padding:30px;}
.box{max-width:580px;margin:0 auto;background:#0B110E;border:1px solid #1B2B23;border-radius:12px;padding:24px;}
.brand{display:flex;align-items:center;gap:12px;margin-bottom:8px;}
.logo{width:38px;height:38px;border-radius:9px;background:rgba(16,185,129,0.12);border:1px solid rgba(16,185,129,0.4);display:flex;align-items:center;justify-content:center;color:#10B981;flex-shrink:0;}
h2{margin:0;color:#ECFDF5;font-size:17px;} p{color:#7F9F8E;font-size:13px;}
.stat{padding:10px 12px;background:#101915;border:1px solid #1B2B23;border-radius:6px;margin:12px 0;font-size:13px;}
label.chk{display:flex;align-items:center;gap:8px;margin:8px 0;font-size:13px;cursor:pointer;}
input[type="file"],input[type="password"],button{padding:8px 12px;border-radius:6px;border:1px solid #1B2B23;background:#050807;color:#ECFDF5;margin-top:6px;}
button{background:#10B981;color:#04120C;font-weight:700;cursor:pointer;border:none;display:inline-flex;align-items:center;gap:6px;}
.ic{width:15px;height:15px;stroke:currentColor;fill:none;stroke-width:2;stroke-linecap:round;stroke-linejoin:round;}
.warn{background:#231313;border:1px solid #5b2323;color:#fca5a5;}
</style></head><body><div class="box">
<div class="brand">
  <div class="logo"><svg style="width:22px;height:22px;stroke:currentColor;fill:none;stroke-width:2;" viewBox="0 0 24 24"><path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/></svg></div>
  <div><h2>AMURAN Monitor — Both Mode (Parent Master Link)</h2><div style="font-size:11.5px;color:#7F9F8E;">Dual-Role Master Endpoint · Developer: BK</div></div>
</div>
<div id="info" class="stat">Loading status...</div>
<h3>Parent Master Privacy &amp; Monitoring Consent</h3>
<label class="chk"><input type="checkbox" id="cContinuous" /> Allow Continuous Monitoring by Parent Master</label>
<label class="chk"><input type="checkbox" id="cPaused" /> Pause Screen Sharing to Parent Master</label>
<label class="chk"><input type="checkbox" id="cRemote" /> Allow Parent Master Remote Control (Mouse, Keyboard, Apps)</label>
<button onclick="savePrivacy()"><svg class="ic" viewBox="0 0 24 24"><polyline points="20 6 9 17 4 12"/></svg>Save Privacy Preferences</button>
<p id="privMsg"></p>
<hr style="border-color:#1B2B23;margin:16px 0;">
<h3>Import Parent Master Key (.amuranauth / .veyonauth)</h3>
<input type="file" id="doc" accept=".amuranauth,.veyonauth,.json" /><br>
<input type="password" id="pw" placeholder="Import Password (if protected)" style="width:260px;" />
<button onclick="imp()"><svg class="ic" viewBox="0 0 24 24"><path d="M21 2l-2 2m-7.61 7.61a5.5 5.5 0 1 1-7.778 7.778 5.5 5.5 0 0 1 7.777-7.777z"/></svg>Import &amp; Connect</button>
<p id="msg"></p>
<hr style="border-color:#1B2B23;margin:16px 0;">
<h3>Stop Student Agent</h3>
<input type="password" id="stopPw" placeholder="Master Password (optional if Parent Master is online)" style="width:260px;" />
<button class="warn" onclick="reqStop()"><svg class="ic" viewBox="0 0 24 24"><polygon points="7.86 2 16.14 2 22 7.86 22 16.14 16.14 22 7.86 22 2 16.14 2 7.86 7.86 2"/></svg>Request Stop / Exit</button>
<p id="stopMsg"></p>
<script>
let privInit=false;
async function load(){
  const r=await fetch('/health');const d=await r.json();
  document.getElementById('info').innerHTML=
    '<b>Host:</b> '+d.hostname+' | <b>Keys Installed:</b> '+d.authorized_count+
    '<br><b>Room/Key:</b> '+(d.key_name||'None')+' | <b>Network:</b> '+(d.network_mode||'auto').toUpperCase()+
    '<br><b>Parent Masters Active:</b> '+(d.active_masters?d.active_masters.length:0);
  if(!privInit){
    document.getElementById('cContinuous').checked=(d.continuous_monitor!==false);
    document.getElementById('cPaused').checked=!!d.monitoring_paused;
    document.getElementById('cRemote').checked=(d.allow_remote_control!==false);
    privInit=true;
  }
}
async function savePrivacy(){
  const r=await fetch('/privacy',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({
    continuous_monitor:document.getElementById('cContinuous').checked,
    monitoring_paused:document.getElementById('cPaused').checked,
    allow_remote_control:document.getElementById('cRemote').checked
  })});
  const d=await r.json();
  document.getElementById('privMsg').textContent=d.ok?'Privacy settings applied immediately!':'Error: '+d.error;
  load();
}
async function imp(){
  const f=document.getElementById('doc').files[0];if(!f)return;const txt=await f.text();
  const pw=document.getElementById('pw').value||'';
  const r=await fetch('/import',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({doc:txt,password:pw})});
  const d=await r.json();
  document.getElementById('msg').textContent=d.ok?'Connected to Parent Master!':'Error: '+d.error;load();
}
async function reqStop(){
  document.getElementById('stopMsg').textContent='Requesting permission...';
  const pw=document.getElementById('stopPw').value||'';
  const r=await fetch('/request-permission',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({action:'stop_agent',password:pw,reason:'Both-mode user requested stop'})});
  const d=await r.json();
  document.getElementById('stopMsg').textContent=d.approved?'Stopped: '+(d.via||'master'):'Denied: '+(d.error||'Permission required');
}
load();setInterval(load,4000);
</script></div></body></html>`

const demoViewerHTML = `<!DOCTYPE html>
<html><head><meta charset="utf-8"><title>AMURAN Monitor — Teacher Screen Demo</title>
<link rel="icon" href="` + svgBrandFavicon + `">
<style>
body{margin:0;background:#020403;color:#ECFDF5;font-family:Segoe UI,sans-serif;display:flex;flex-direction:column;height:100vh;}
header{background:#0B110E;border-bottom:1px solid #1B2B23;padding:8px 16px;display:flex;justify-content:space-between;font-size:13px;}
main{flex:1;display:flex;align-items:center;justify-content:center;overflow:hidden;}
img{max-width:100%;max-height:100%;}
</style></head><body>
<header><span><b>AMURAN Monitor</b> — Live Teacher Broadcast</span><span style="color:#10B981;">E2EE Encrypted Stream · BK</span></header>
<main><img id="screen" alt="Waiting for teacher screen..." /></main>
<script>
const ws=new WebSocket((location.protocol==='https:'?'wss:':'ws:')+'//'+location.host+'/ws/demo');
ws.onmessage=e=>{const m=JSON.parse(e.data);if(m.type==='demo_frame'){document.getElementById('screen').src='data:image/jpeg;base64,'+m.payload.data_b64;}
else if(m.type==='demo_end'){document.body.innerHTML='<div style="margin:auto;color:#10B981;font-size:18px;">Teacher Demo Ended. You may close this tab.</div>';}};
</script></body></html>`

func importDocInteractive(rt *agentRuntime, b []byte, pw string, allowPrompt bool) error {
	err := rt.applyOnboardingDoc(b, pw)
	if !allowPrompt {
		return err
	}
	for attempt := 0; attempt < 3 && (errors.Is(err, crypto.ErrPasswordRequired) || errors.Is(err, crypto.ErrWrongPassword)); attempt++ {
		prompt := "Enter the Master Import Password to install this .amuranauth / .veyonauth key:"
		if errors.Is(err, crypto.ErrWrongPassword) {
			prompt = "Incorrect password. Re-enter the Master Import Password:"
		}
		entered := win32.PromptPassword("AMURAN Monitor — Import Password Required", prompt)
		if entered == "" {
			return err
		}
		err = rt.applyOnboardingDoc(b, entered)
	}
	return err
}

func forwardWorkerArgs(listen string, relay string, location string, role string, readOnly bool, noStartup bool) []string {
	args := []string{"--worker", "--no-prompt"}
	if listen != "" {
		args = append(args, "--listen", listen)
	}
	if relay != "" {
		args = append(args, "--relay", relay)
	}
	if location != "" {
		args = append(args, "--location", location)
	}
	if role != "" {
		args = append(args, "--role", role)
	}
	if readOnly {
		args = append(args, "--read-only")
	}
	if noStartup {
		args = append(args, "--no-startup")
	}
	return args
}

func runWatchdog(suffix string, workerArgs []string, startGuardian bool) {
	wMutexName := `Local\AMURANMonitorWatchdog` + suffix
	aMutexName := `Local\AMURANMonitorAgent` + suffix
	gMutexName := `Local\AMURANMonitorGuardian` + suffix
	wh, ok := win32.AcquireSingleInstanceMutex(wMutexName)
	if !ok {
		return
	}
	defer win32.ReleaseMutexHandle(wh)

	exe, err := os.Executable()
	if err != nil {
		return
	}
	gArgs := append([]string{"--guardian", "--no-prompt"}, workerArgs[2:]...)
	if startGuardian && !win32.IsMutexHeld(gMutexName) {
		_ = win32.LaunchHiddenDetached(exe, gArgs...)
	}
	ticks := 0
	for {
		if loadConfig().MasterStopped {
			log.Printf("[amuran-watchdog] MasterStopped persisted; supervisor exiting.")
			return
		}
		if startGuardian && ticks%10 == 0 && !win32.IsMutexHeld(gMutexName) {
			_ = win32.LaunchHiddenDetached(exe, gArgs...)
		}
		if !win32.IsMutexHeld(aMutexName) {
			log.Printf("[amuran-watchdog] worker inactive; launching detached student agent worker...")
			if err := win32.LaunchHiddenDetached(exe, workerArgs...); err != nil {
				log.Printf("[amuran-watchdog] worker spawn failed: %v", err)
			}
			time.Sleep(800 * time.Millisecond)
			ticks++
			continue
		}
		ticks++
		time.Sleep(600 * time.Millisecond)
	}
}

// runGuardian acts as a separate resilient tier that automatically restores Watchdog+Worker within ~10s
// if a user kills the agent from Task Manager, until Master authorizes Stop.
func runGuardian(suffix string, workerArgs []string) {
	gMutexName := `Local\AMURANMonitorGuardian` + suffix
	wMutexName := `Local\AMURANMonitorWatchdog` + suffix
	aMutexName := `Local\AMURANMonitorAgent` + suffix
	gh, ok := win32.AcquireSingleInstanceMutex(gMutexName)
	if !ok {
		return
	}
	defer win32.ReleaseMutexHandle(gh)

	exe, err := os.Executable()
	if err != nil {
		return
	}
	wArgs := append([]string{"--watchdog", "--no-prompt"}, workerArgs[2:]...)
	missingFor := 0
	for {
		time.Sleep(2 * time.Second)
		if loadConfig().MasterStopped {
			log.Printf("[amuran-guardian] MasterStopped persisted; guardian exiting cleanly.")
			return
		}
		if !win32.IsMutexHeld(wMutexName) && !win32.IsMutexHeld(aMutexName) {
			missingFor += 2
			if missingFor >= 10 {
				log.Printf("[amuran-guardian] agent stopped unexpectedly; auto-reopening after 10s...")
				_ = win32.LaunchHiddenDetached(exe, wArgs...)
				missingFor = 0
				time.Sleep(2 * time.Second)
			}
		} else {
			missingFor = 0
		}
	}
}

func isLoopbackRequest(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func initAgentFileLogging() {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return
	}
	logDir := filepath.Join(home, ".amuran-monitor", "logs")
	_ = os.MkdirAll(logDir, 0755)
	logFile := filepath.Join(logDir, "agent.log")
	if st, err := os.Stat(logFile); err == nil && st.Size() > 512*1024 {
		_ = os.Truncate(logFile, 0)
	}
	if f, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644); err == nil {
		log.SetOutput(io.MultiWriter(os.Stderr, f))
	}
}

func main() {
	debug.SetGCPercent(50)
	debug.SetMemoryLimit(64 << 20)
	initAgentFileLogging()
	importDoc := flag.String("import", "", "Import .amuranauth or .veyonauth onboarding document and auto-connect")
	importPEM := flag.String("import-pem", "", "Import real Veyon public .pem key file")
	coMasterPEM := flag.String("add-comaster", "", "Authorize an additional Co-Master public .pem key")
	password := flag.String("password", "", "Import password / Master Admin password")
	keyName := flag.String("key-name", "", "Key name")
	relayURL := flag.String("relay", "", "WAN Relay WebSocket URL")
	location := flag.String("location", "", "Classroom/location name")
	listen := flag.String("listen", "", "LAN direct WebSocket listen address (default :12100)")
	networkMode := flag.String("network-mode", "", "Network mode: auto (default) or lan_only")
	installRole := flag.String("role", "", "Install role override when unconfigured (student or both)")
	readOnly := flag.Bool("read-only", false, "View-only mode: disable remote input, app launch, and power control")
	noPrompt := flag.Bool("no-prompt", false, "Do not open GUI file dialog when unconfigured")
	background := flag.Bool("background", false, "Launch background resilient watchdog and exit immediately")
	watchdog := flag.Bool("watchdog", false, "Run supervised background watchdog loop restarting unexpected exits")
	guardian := flag.Bool("guardian", false, "Run independent 10s recovery tier restarting watchdog/worker if force-killed")
	worker := flag.Bool("worker", false, "Internal supervised worker mode")
	resume := flag.Bool("resume", false, "Clear prior MasterStopped state and resume agent monitoring")
	noStartup := flag.Bool("no-startup", false, "Do not register Windows HKCU Run startup entry")
	flag.Parse()

	ks := crypto.NewKeyStore(crypto.DefaultKeyStoreDir())
	cfg := loadConfig()
	if *resume && cfg.MasterStopped {
		cfg.MasterStopped = false
		_ = saveConfig(cfg)
	}
	rt := newAgentRuntime(cfg, ks)
	rt.noStartup = *noStartup

	suffix := ""
	if *listen != "" && *listen != ":12100" {
		suffix = "_" + strconv.Itoa(listenPort(*listen))
	}

	if *importDoc != "" {
		b, err := os.ReadFile(*importDoc)
		if err != nil {
			log.Fatalf("failed to read onboarding doc: %v", err)
		}
		if err := importDocInteractive(rt, b, *password, !*noPrompt); err != nil {
			log.Fatalf("invalid onboarding doc: %v", err)
		}
		log.Printf("[amuran-agent] imported onboarding doc: key=%s network_mode=%s authorized_masters=%d relay=%s",
			rt.cfg.KeyName, rt.cfg.NetworkMode, len(rt.cfg.AuthorizedMasters), rt.cfg.RelayURL)
	}

	if *importPEM != "" {
		if *keyName == "" {
			log.Fatal("--key-name is required with --import-pem")
		}
		if len(rt.authKeys) > 0 && rt.cfg.AdminHashB64 != "" {
			pw := *password
			if pw == "" && !*noPrompt {
				pw = win32.PromptPassword("AMURAN Monitor — Password Required", "Enter Master Password to update installed PEM keys:")
			}
			if pw == "" || !crypto.VerifyPassword(pw, rt.cfg.AdminHashB64) {
				log.Fatal("rejected --import-pem: valid Master password required to overwrite existing protected setup")
			}
		}
		b, err := os.ReadFile(*importPEM)
		if err != nil {
			log.Fatalf("failed to read PEM: %v", err)
		}
		info, err := ks.ImportPEM(*keyName, b, true)
		if err != nil {
			log.Fatalf("failed to import PEM: %v", err)
		}
		rt.mu.Lock()
		rt.cfg.KeyName = info.Name
		rt.cfg.Fingerprint = info.Fingerprint
		rt.cfg.RoomID = info.Fingerprint
		rt.cfg.MasterStopped = false
		rt.cfg.AuthorizedMasters = append(rt.cfg.AuthorizedMasters, crypto.AuthorizedMaster{
			KeyName:      info.Name,
			Role:         "primary_master",
			PublicKeyPEM: string(b),
			Fingerprint:  info.Fingerprint,
		})
		_ = saveConfig(rt.cfg)
		saveEnrolledKeyDoc(rt.cfg)
		rt.mu.Unlock()
		rt.reloadAuthorizedKeys()
		rt.registerStartupIfConfigured()
	}

	if *coMasterPEM != "" {
		b, err := os.ReadFile(*coMasterPEM)
		if err != nil {
			log.Fatalf("failed to read co-master PEM: %v", err)
		}
		name := *keyName
		if name == "" {
			name = "co-master"
		}
		info, err := ks.ImportPEM(name, b, true)
		if err != nil {
			log.Fatalf("failed to import co-master PEM: %v", err)
		}
		rt.mu.Lock()
		rt.cfg.AuthorizedMasters = append(rt.cfg.AuthorizedMasters, crypto.AuthorizedMaster{
			KeyName:      info.Name,
			Role:         "co_master",
			PublicKeyPEM: string(b),
			Fingerprint:  info.Fingerprint,
		})
		_ = saveConfig(rt.cfg)
		saveEnrolledKeyDoc(rt.cfg)
		rt.mu.Unlock()
		rt.reloadAuthorizedKeys()
	}

	rt.mu.Lock()
	if *keyName != "" && rt.cfg.KeyName == "" {
		rt.cfg.KeyName = *keyName
	}
	if *relayURL != "" {
		rt.cfg.RelayURL = *relayURL
	}
	if *location != "" {
		rt.cfg.Location = *location
	}
	if *listen != "" {
		rt.cfg.ListenAddr = *listen
	}
	if *networkMode == "lan_only" || *networkMode == "auto" {
		rt.cfg.NetworkMode = *networkMode
	}
	if *readOnly {
		rt.cfg.ReadOnly = true
	}
	if diskRole := readInstalledRoleFromDisk(); diskRole != "" {
		rt.cfg.InstallRole = diskRole
	} else if *installRole == "both" {
		rt.cfg.InstallRole = "both"
	} else if rt.cfg.InstallRole != "both" {
		rt.cfg.InstallRole = "student"
	}
	if rt.cfg.InstallRole != "both" {
		rt.cfg.MonitoringPaused = false
		rt.cfg.ContinuousMonitor = true
		rt.cfg.AllowRemoteControl = !rt.cfg.ReadOnly
	}
	_ = saveConfig(rt.cfg)
	hasKeys := len(rt.authKeys) > 0
	rt.mu.Unlock()

	// Auto self-import from dedicated enrolled-key.amuranauth (persists across reboots/reinstalls/cross-ISP until Master unpairs)
	if !hasKeys && *importDoc == "" && *importPEM == "" && !rt.cfg.MasterStopped {
		if b, err := os.ReadFile(enrolledKeyPath()); err == nil {
			if err := rt.applyOnboardingDoc(b, ""); err == nil {
				log.Printf("[amuran-agent] auto-imported saved key file: %s (relay=%s)", enrolledKeyPath(), rt.cfg.RelayURL)
				hasKeys = len(rt.authKeys) > 0
			}
		}
	} else if hasKeys && !rt.cfg.MasterStopped {
		if _, err := os.Stat(enrolledKeyPath()); err != nil {
			rt.mu.RLock()
			cfgSnap := rt.cfg
			rt.mu.RUnlock()
			saveEnrolledKeyDoc(cfgSnap)
		}
	}

	// Normal-user auto-onboarding before backgrounding if still unconfigured
	if !hasKeys && *importDoc == "" && *importPEM == "" {
		if nearby := autoFindOnboardingNearby(); nearby != "" {
			if b, err := os.ReadFile(nearby); err == nil {
				if err := importDocInteractive(rt, b, *password, !*noPrompt); err == nil {
					log.Printf("[amuran-agent] auto-imported nearby onboarding file: %s", nearby)
					hasKeys = true
				}
			}
		}
		if !hasKeys && !*noPrompt && !*worker && !*background && !*watchdog && !*guardian {
			if picked, err := win32.OpenFileDialog("AMURAN Monitor Student — Select Onboarding File (.amuranauth / .veyonauth)"); err == nil && picked != "" {
				if b, err := os.ReadFile(picked); err == nil {
					if err := importDocInteractive(rt, b, *password, true); err == nil {
						log.Printf("[amuran-agent] imported selected file: %s", picked)
						hasKeys = true
					} else if err != nil {
						win32.ShowTextMessage("AMURAN Monitor — Import Failed", "Could not import onboarding document:\n"+err.Error())
					}
				}
			}
		}
		if hasKeys && !*noPrompt && !*worker && rt.cfg.PreferredTransport == "tailscale" {
			tsInst, tsExe, tsIP := win32.DetectTailscale()
			if !tsInst || tsIP == "" {
				if win32.ConfirmPrompt("AMURAN Monitor Student — Tailscale Permission", "Your teacher configured Tailscale for cross-ISP classroom connection.\n\nAllow AMURAN Student to download/install Tailscale (if missing) and connect this PC?") {
					var err error
					if !tsInst {
						tsExe, err = win32.InstallWingetPackage("Tailscale.Tailscale")
					}
					if err == nil && tsExe != "" {
						win32.OpenAMURANFirewallPorts()
						ip, loginURL, connErr := win32.EnsureTailscaleConnected(tsExe)
						if connErr == nil && loginURL != "" && ip == "" {
							win32.ShowTextMessage("AMURAN Monitor — Tailscale Sign-In", "Please complete Tailscale login in your browser to link this Student PC:\n"+loginURL)
						}
					}
				}
			}
		}
	}

	if *background {
		exe, err := os.Executable()
		if err != nil {
			log.Fatalf("cannot resolve executable: %v", err)
		}
		wArgs := append([]string{"--watchdog", "--no-prompt"}, forwardWorkerArgs(*listen, *relayURL, *location, *installRole, *readOnly, *noStartup)[2:]...)
		if err := win32.LaunchHiddenDetached(exe, wArgs...); err != nil {
			log.Fatalf("failed to launch background watchdog: %v", err)
		}
		log.Printf("[amuran-agent] background resilient watchdog launched.")
		return
	}

	if *guardian {
		runGuardian(suffix, forwardWorkerArgs(*listen, *relayURL, *location, *installRole, *readOnly, *noStartup))
		return
	}

	if *watchdog {
		runWatchdog(suffix, forwardWorkerArgs(*listen, *relayURL, *location, *installRole, *readOnly, *noStartup), true)
		return
	}

	mh, acquired := win32.AcquireSingleInstanceMutex(`Local\AMURANMonitorAgent` + suffix)
	if !acquired {
		log.Printf("[amuran-agent] already running in background (single-instance mutex held); exiting duplicate.")
		return
	}
	rt.mutexHandle = mh
	defer win32.ReleaseMutexHandle(mh)

	if hasKeys && !rt.cfg.MasterStopped {
		rt.registerStartupIfConfigured()
	}

	// Mutual peer supervision: keep detached watchdog alive so Task Manager single-kill cannot drop monitoring unless Master authorizes Stop.
	if !rt.noStartup {
		go func() {
			wMutexName := `Local\AMURANMonitorWatchdog` + suffix
			exe, err := os.Executable()
			if err != nil {
				return
			}
			wArgs := append([]string{"--watchdog", "--no-prompt"}, forwardWorkerArgs(*listen, *relayURL, *location, *installRole, *readOnly, *noStartup)[2:]...)
			for {
				time.Sleep(2 * time.Second)
				rt.mu.RLock()
				stopped := rt.cfg.MasterStopped
				authed := len(rt.authKeys) > 0
				rt.mu.RUnlock()
				if stopped {
					return
				}
				if authed && !win32.IsMutexHeld(wMutexName) {
					_ = win32.LaunchHiddenDetached(exe, wArgs...)
					time.Sleep(2 * time.Second)
				}
			}
		}()
	}

	if !hasKeys {
		log.Printf("[amuran-agent] SECURITY FAIL-CLOSED: 0 authorized master keys installed. Open http://127.0.0.1%s to import .amuranauth / .veyonauth.", rt.cfg.ListenAddr)
	} else {
		log.Printf("[amuran-agent] loaded %d authorized master key(s) (mode=%s, E2EE AES-256-GCM + RSA-4096)", len(rt.authKeys), rt.cfg.NetworkMode)
	}

	startLANDiscoveryResponder(rt)

	// LAN/Tailscale WebSocket + local Agent Status & Demo Viewer HTTP Server
	go func() {
		mux := http.NewServeMux()
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			if rt.effectiveRole() == "both" {
				_, _ = w.Write([]byte(bothModeAgentHTML))
			} else {
				_, _ = w.Write([]byte(studentOnlyStatusHTML))
			}
		})
		mux.HandleFunc("/privacy", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if rt.effectiveRole() != "both" {
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"ok":    false,
					"error": "locked: Student-Only installations cannot alter monitoring or control permissions",
				})
				return
			}
			if r.Method == "GET" {
				rt.mu.RLock()
				res := map[string]interface{}{
					"ok":                   true,
					"install_role":         rt.cfg.InstallRole,
					"monitoring_paused":    rt.cfg.MonitoringPaused,
					"continuous_monitor":   rt.cfg.ContinuousMonitor,
					"allow_remote_control": rt.cfg.AllowRemoteControl,
				}
				rt.mu.RUnlock()
				_ = json.NewEncoder(w).Encode(res)
				return
			}
			if r.Method != "POST" {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			var req struct {
				MonitoringPaused   *bool `json:"monitoring_paused"`
				ContinuousMonitor  *bool `json:"continuous_monitor"`
				AllowRemoteControl *bool `json:"allow_remote_control"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "error": err.Error()})
				return
			}
			rt.mu.Lock()
			if req.MonitoringPaused != nil {
				rt.cfg.MonitoringPaused = *req.MonitoringPaused
			}
			if req.ContinuousMonitor != nil {
				rt.cfg.ContinuousMonitor = *req.ContinuousMonitor
			}
			if req.AllowRemoteControl != nil {
				rt.cfg.AllowRemoteControl = *req.AllowRemoteControl
			}
			cfgCopy := rt.cfg
			rt.mu.Unlock()
			_ = saveConfig(cfgCopy)
			rt.broadcastHeartbeatToSessions()
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"ok":                   true,
				"monitoring_paused":    cfgCopy.MonitoringPaused,
				"continuous_monitor":   cfgCopy.ContinuousMonitor,
				"allow_remote_control": cfgCopy.AllowRemoteControl,
			})
		})
		mux.HandleFunc("/demo", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(demoViewerHTML))
		})
		mux.HandleFunc("/import", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" {
				http.Error(w, "POST required", 405)
				return
			}
			body, err := io.ReadAll(io.LimitReader(r.Body, 2*1024*1024))
			if err != nil {
				http.Error(w, "read failed", 400)
				return
			}
			docBytes := body
			pw := r.Header.Get("X-Import-Password")
			if pw == "" {
				pw = r.URL.Query().Get("password")
			}
			var wrapped struct {
				Doc      json.RawMessage `json:"doc"`
				Password string          `json:"password"`
			}
			if json.Unmarshal(body, &wrapped) == nil && len(wrapped.Doc) > 0 {
				var docStr string
				if json.Unmarshal(wrapped.Doc, &docStr) == nil && docStr != "" {
					docBytes = []byte(docStr)
				} else {
					docBytes = wrapped.Doc
				}
				if wrapped.Password != "" {
					pw = wrapped.Password
				}
			}
			w.Header().Set("Content-Type", "application/json")
			if err := rt.applyOnboardingDoc(docBytes, pw); err != nil {
				_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "error": err.Error()})
				return
			}
			tsInst, _, tsIP := win32.DetectTailscale()
			needsTS := (rt.cfg.PreferredTransport == "tailscale") && (!tsInst || tsIP == "")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"ok":                         true,
				"network_mode":               rt.cfg.NetworkMode,
				"startup_enabled":            rt.cfg.StartupEnabled,
				"preferred_transport":        rt.cfg.PreferredTransport,
				"needs_tailscale_permission": needsTS,
				"tailscale_installed":        tsInst,
				"tailscale_ip":               tsIP,
			})
		})
		mux.HandleFunc("/setup-tailscale", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" {
				http.Error(w, "POST required", 405)
				return
			}
			if !isLoopbackRequest(r) {
				http.Error(w, "loopback required", 403)
				return
			}
			var req struct {
				ConfirmPermission bool `json:"confirm_permission"`
				UseNativePrompt   bool `json:"use_native_prompt"`
			}
			_ = json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req)
			confirmed := req.ConfirmPermission
			if req.UseNativePrompt && !confirmed {
				confirmed = win32.ConfirmPrompt(
					"AMURAN Monitor Student — Tailscale Permission",
					"Allow AMURAN Student to download/install Tailscale (if missing) and connect this PC for cross-ISP monitoring?",
				)
			}
			w.Header().Set("Content-Type", "application/json")
			if !confirmed {
				w.WriteHeader(403)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "error": "Explicit permission required before installing or connecting Tailscale"})
				return
			}
			tsInst, tsExe, _ := win32.DetectTailscale()
			if !tsInst {
				var err error
				tsExe, err = win32.InstallWingetPackage("Tailscale.Tailscale")
				if err != nil {
					w.WriteHeader(500)
					_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "error": "Tailscale install failed: " + err.Error()})
					return
				}
			}
			win32.OpenAMURANFirewallPorts()
			ip, loginURL, err := win32.EnsureTailscaleConnected(tsExe)
			if err != nil {
				w.WriteHeader(500)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "error": err.Error(), "login_url": loginURL})
				return
			}
			select {
			case rt.relayTrig <- struct{}{}:
			default:
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"ok":         true,
				"ip":         ip,
				"login_url":  loginURL,
				"needs_auth": loginURL != "" && ip == "",
			})
		})
		mux.HandleFunc("/request-permission", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" {
				http.Error(w, "POST required", 405)
				return
			}
			if !isLoopbackRequest(r) {
				http.Error(w, "loopback required", 403)
				return
			}
			var req struct {
				Action   string `json:"action"`
				Password string `json:"password"`
				Reason   string `json:"reason"`
			}
			_ = json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req)
			if req.Action == "" {
				req.Action = "uninstall"
			}
			approved, offline, hasPassword, allowFallback, via, msg := rt.requestMasterPermission(req.Action, req.Reason, req.Password)
			w.Header().Set("Content-Type", "application/json")
			resp := map[string]interface{}{
				"approved":                approved,
				"offline":                 offline,
				"has_password":            hasPassword,
				"allow_password_fallback": allowFallback,
				"via":                     via,
			}
			if approved {
				resp["message"] = msg
			} else {
				resp["error"] = msg
			}
			_ = json.NewEncoder(w).Encode(resp)
		})
		mux.HandleFunc("/ws/demo", func(w http.ResponseWriter, r *http.Request) {
			c, err := ws.Upgrade(w, r)
			if err != nil {
				return
			}
			rt.demoMu.Lock()
			rt.demoConns[c] = true
			last := rt.lastDemo
			rt.demoMu.Unlock()
			if last != nil {
				b, _ := json.Marshal(map[string]interface{}{"type": "demo_frame", "payload": last})
				_ = c.WriteText(b)
			}
			defer func() {
				rt.demoMu.Lock()
				delete(rt.demoConns, c)
				rt.demoMu.Unlock()
				_ = c.Close()
			}()
			for {
				if _, _, err := c.ReadMessage(); err != nil {
					return
				}
			}
		})
		mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
			c, err := ws.Upgrade(w, r)
			if err != nil {
				return
			}
			rt.handleConn(c, "lan")
		})
		mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(rt.info("lan"))
		})
		// Bind listener with automatic free-port fallback so real Veyon (:11100) or other apps never block startup
		ln, err := net.Listen("tcp", rt.cfg.ListenAddr)
		if err != nil {
			for p := 12101; p <= 12120; p++ {
				tryAddr := fmt.Sprintf(":%d", p)
				if l2, e2 := net.Listen("tcp", tryAddr); e2 == nil {
					ln = l2
					rt.mu.Lock()
					rt.cfg.ListenAddr = tryAddr
					rt.mu.Unlock()
					break
				}
			}
		}
		if ln == nil {
			log.Printf("[amuran-agent] LAN listener error: %v", err)
			return
		}
		log.Printf("[amuran-agent] LAN/Tailscale listener on %s (agent_id=%s)", rt.cfg.ListenAddr, rt.cfg.AgentID)
		go win32.OpenAMURANFirewallPorts()
		if err := http.Serve(ln, mux); err != nil {
			log.Printf("[amuran-agent] LAN listener error: %v", err)
		}
	}()

	// Fast network/wake watcher (1.5s) so switching Wi-Fi/ISP triggers near-instant reconnect
	go func() {
		lip, tip, _ := detectNetwork()
		prevNet := lip + "|" + tip
		for {
			time.Sleep(1500 * time.Millisecond)
			l2, t2, _ := detectNetwork()
			curNet := l2 + "|" + t2
			if curNet != prevNet {
				prevNet = curNet
				log.Printf("[amuran-agent] network interface changed (%s); refreshing WAN relay link", curNet)
				rt.mu.Lock()
				rc := rt.relayConn
				rt.mu.Unlock()
				if rc != nil {
					_ = rc.Close()
				}
				select {
				case rt.relayTrig <- struct{}{}:
				default:
				}
			}
		}
	}()

	// Outbound WAN Relay loop (auto-restarts when onboarding doc imported or network mode switched)
	go func() {
		for {
			rt.mu.RLock()
			rURL := rt.cfg.RelayURL
			aid := rt.cfg.AgentID
			nMode := rt.cfg.NetworkMode
			stopped := rt.cfg.MasterStopped
			rSec := rt.cfg.RoomSecret
			rt.mu.RUnlock()
			if stopped {
				return
			}
			if rURL == "" || nMode == "lan_only" {
				select {
				case <-rt.relayTrig:
				case <-time.After(2 * time.Second):
				}
				continue
			}
			room := rt.roomID()
			wsURL := strings.TrimRight(rURL, "/") + "/ws/agent?room=" + room + "&id=" + aid
			if rSec != "" {
				wsURL += "&admit=" + crypto.ComputeRoomAdmitTag(rSec, room)
			}
			log.Printf("[amuran-agent] connecting to WAN relay: %s", wsURL)
			c, err := ws.DialTimeout(wsURL, 4*time.Second)
			if err != nil {
				select {
				case <-rt.relayTrig:
				case <-time.After(900 * time.Millisecond):
				}
				continue
			}
			log.Printf("[amuran-agent] connected to WAN relay!")
			rt.mu.Lock()
			rt.relayConn = c
			rt.mu.Unlock()
			rt.handleConn(c, "relay")
			rt.mu.Lock()
			if rt.relayConn == c {
				rt.relayConn = nil
			}
			rt.mu.Unlock()
			select {
			case <-rt.relayTrig:
			case <-time.After(1 * time.Second):
			}
		}
	}()

	select {}
}
