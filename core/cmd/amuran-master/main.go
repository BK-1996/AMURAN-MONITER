package main

import (
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"amuran-monitor/pkg/crypto"
	"amuran-monitor/pkg/protocol"
	"amuran-monitor/pkg/win32"
	"amuran-monitor/pkg/ws"
)

type ComputerEntry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	MAC      string `json:"mac,omitempty"`
	Location string `json:"location"`
}

type MasterConfig struct {
	MasterID           string          `json:"master_id"`
	ActiveKey          string          `json:"active_key"`
	RoomID             string          `json:"room_id,omitempty"`
	RoomSecret         string          `json:"room_secret,omitempty"`
	PreferredTransport string          `json:"preferred_transport,omitempty"`
	RelayURL           string          `json:"relay_url"`
	DefaultAgentPort   int             `json:"default_agent_port,omitempty"`
	DefaultLocation    string          `json:"default_location,omitempty"`
	DefaultNetworkMode string          `json:"default_network_mode,omitempty"`
	Computers          []ComputerEntry `json:"computers"`
}

type agentSession struct {
	SessionID string
	Role      string
	AEAD      cipher.AEAD
	SendSeq   uint64
	RecvSeq   uint64
	Conn      *ws.Conn
}

type pendingMasterECDH struct {
	Priv *ecdh.PrivateKey
	Pub  string
	Ch   []byte
}

type masterServer struct {
	ks           *crypto.KeyStore
	cfgPath      string
	installRole  string
	mu           sync.RWMutex
	cfg         MasterConfig
	agents      map[string]*protocol.AgentInfo
	lastSeenAt  map[string]time.Time
	lastAuthReq map[string]time.Time
	frames      map[string]*protocol.ScreenFrame
	lanConns     map[string]*ws.Conn
	lanWanted    map[string]ComputerEntry
	lanLoops     map[string]bool
	agentSess    map[string]*agentSession
	pendingECDH  map[string]pendingMasterECDH
	permRequests map[string]protocol.PermissionRequest
	relayConn    *ws.Conn
	uiMu        sync.Mutex
	uiConns     map[*ws.Conn]bool

	demoMu      sync.Mutex
	demoTargets map[string]bool
	demoRunning bool
}

func newMasterServer(ks *crypto.KeyStore, cfgPath string) *masterServer {
	ms := &masterServer{
		ks:          ks,
		cfgPath:     cfgPath,
		agents:      make(map[string]*protocol.AgentInfo),
		lastSeenAt:  make(map[string]time.Time),
		lastAuthReq: make(map[string]time.Time),
		frames:      make(map[string]*protocol.ScreenFrame),
		lanConns:     make(map[string]*ws.Conn),
		lanWanted:    make(map[string]ComputerEntry),
		lanLoops:     make(map[string]bool),
		agentSess:    make(map[string]*agentSession),
		pendingECDH:  make(map[string]pendingMasterECDH),
		permRequests: make(map[string]protocol.PermissionRequest),
		uiConns:      make(map[*ws.Conn]bool),
		demoTargets: make(map[string]bool),
	}
	ms.loadConfig()
	return ms
}

func (ms *masterServer) loadConfig() {
	ms.cfg = MasterConfig{RelayURL: "ws://127.0.0.1:8443"}
	if b, err := os.ReadFile(ms.cfgPath); err == nil {
		_ = json.Unmarshal(b, &ms.cfg)
	}
	if ms.cfg.DefaultAgentPort == 0 {
		ms.cfg.DefaultAgentPort = 12100
	}
	if ms.cfg.DefaultLocation == "" {
		ms.cfg.DefaultLocation = "Lab-01"
	}
	if ms.cfg.DefaultNetworkMode != "lan_only" {
		ms.cfg.DefaultNetworkMode = "auto"
	}
	if ms.cfg.MasterID == "" {
		var rnd [6]byte
		_, _ = rand.Read(rnd[:])
		ms.cfg.MasterID = "master-" + hex.EncodeToString(rnd[:])
	}
	if ms.cfg.ActiveKey == "" {
		if keys, err := ms.ks.ListKeys(); err == nil {
			for _, k := range keys {
				if k.Type == "private" {
					ms.cfg.ActiveKey = k.Name
					break
				}
			}
		}
	}
}

func (ms *masterServer) saveConfig() {
	ms.mu.RLock()
	b, _ := json.MarshalIndent(ms.cfg, "", "  ")
	ms.mu.RUnlock()
	_ = os.MkdirAll(filepath.Dir(ms.cfgPath), 0755)
	_ = os.WriteFile(ms.cfgPath, b, 0600)
}

func (ms *masterServer) restartRelay() {
	ms.mu.Lock()
	if ms.relayConn != nil {
		_ = ms.relayConn.Close()
		ms.relayConn = nil
	}
	ms.mu.Unlock()
}

func (ms *masterServer) broadcastUI(msgType string, payload interface{}) {
	b, err := protocol.MakeEnvelope(msgType, "master", "", "", payload)
	if err != nil {
		return
	}
	ms.uiMu.Lock()
	var dead []*ws.Conn
	for c := range ms.uiConns {
		if err := c.WriteText(b); err != nil {
			dead = append(dead, c)
		}
	}
	for _, c := range dead {
		delete(ms.uiConns, c)
		_ = c.Close()
	}
	ms.uiMu.Unlock()
}

func (ms *masterServer) activeFingerprint() string {
	ms.mu.RLock()
	keyName := ms.cfg.ActiveKey
	ms.mu.RUnlock()
	if keyName == "" {
		return "default"
	}
	priv, err := ms.ks.LoadPrivateKey(keyName)
	if err != nil {
		return "default"
	}
	return crypto.PublicKeyFingerprint(&priv.PublicKey)
}

func (ms *masterServer) effectiveRoomID() string {
	ms.mu.RLock()
	r := ms.cfg.RoomID
	ms.mu.RUnlock()
	if r != "" {
		return r
	}
	return ms.activeFingerprint()
}

func (ms *masterServer) effectiveRoomSecret() string {
	ms.mu.RLock()
	custom := ms.cfg.RoomSecret
	keyName := ms.cfg.ActiveKey
	ms.mu.RUnlock()
	if custom != "" {
		return custom
	}
	if keyName == "" {
		return ""
	}
	sec, err := ms.ks.EnsureRoomSecret(keyName)
	if err != nil {
		return ""
	}
	return sec
}

func isNonLoopbackIP(ipStr string) bool {
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	return ip != nil && !ip.IsLoopback() && !ip.IsUnspecified()
}

func sameAgentIP(a, b *protocol.AgentInfo) bool {
	if a == nil || b == nil {
		return false
	}
	if isNonLoopbackIP(a.LocalIP) && isNonLoopbackIP(b.LocalIP) && a.LocalIP == b.LocalIP {
		return true
	}
	if isNonLoopbackIP(a.TailscaleIP) && isNonLoopbackIP(b.TailscaleIP) && a.TailscaleIP == b.TailscaleIP {
		return true
	}
	return false
}

func (ms *masterServer) handleIncomingEnvelope(conn *ws.Conn, raw []byte) {
	var env protocol.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return
	}
	switch env.Type {
	case "register", "heartbeat":
		var info protocol.AgentInfo
		if err := json.Unmarshal(env.Payload, &info); err == nil {
			var removedIDs []string
			ms.mu.Lock()
			for oldID, oldInfo := range ms.agents {
				if oldID != info.ID && sameAgentIP(oldInfo, &info) {
					delete(ms.agents, oldID)
					delete(ms.lastSeenAt, oldID)
					delete(ms.lastAuthReq, oldID)
					if oldFr, hasFr := ms.frames[oldID]; hasFr {
						if ms.frames[info.ID] == nil {
							frCopy := *oldFr
							frCopy.AgentID = info.ID
							ms.frames[info.ID] = &frCopy
						}
						delete(ms.frames, oldID)
					}
					if oldConn := ms.lanConns[oldID]; oldConn != nil && oldConn != conn {
						_ = oldConn.Close()
						delete(ms.lanConns, oldID)
					}
					delete(ms.lanWanted, oldID)
					delete(ms.agentSess, oldID)
					removedIDs = append(removedIDs, oldID)
				}
			}
			ms.agents[info.ID] = &info
			ms.lastSeenAt[info.ID] = time.Now()
			_, hasSess := ms.agentSess[info.ID]
			masterAuthedOnAgent := false
			for _, am := range info.ActiveMasters {
				if am.MasterID == ms.cfg.MasterID {
					masterAuthedOnAgent = true
					break
				}
			}
			if hasSess && !masterAuthedOnAgent && time.Since(ms.lastAuthReq[info.ID]) > 3*time.Second {
				// Agent reconnected and wiped its old session; drop stale Master session so we re-auth immediately
				delete(ms.agentSess, info.ID)
				hasSess = false
			}
			canReq := !hasSess && time.Since(ms.lastAuthReq[info.ID]) > 3*time.Second
			if canReq {
				ms.lastAuthReq[info.ID] = time.Now()
			}
			ms.mu.Unlock()
			for _, rid := range removedIDs {
				ms.broadcastUI("agent_removed", map[string]string{"id": rid})
			}
			ms.broadcastUI("agent_update", info)
			if canReq {
				req, _ := protocol.MakeEnvelope("auth_request", ms.cfg.MasterID, info.ID, ms.effectiveRoomID(), nil)
				_ = conn.WriteText(req)
			}
		}

	case "agent_offline":
		var m map[string]string
		if err := json.Unmarshal(env.Payload, &m); err == nil {
			id := m["id"]
			ms.mu.Lock()
			if a, ok := ms.agents[id]; ok {
				a.Online = false
				ms.broadcastUI("agent_update", a)
			}
			delete(ms.agentSess, id)
			ms.mu.Unlock()
		}

	case "auth_challenge":
		var ch protocol.AuthChallenge
		if err := json.Unmarshal(env.Payload, &ch); err != nil {
			return
		}
		ms.mu.RLock()
		activeName := ms.cfg.ActiveKey
		ms.mu.RUnlock()
		keyName := activeName
		priv, err := ms.ks.LoadPrivateKey(keyName)
		if err != nil && ch.KeyName != "" {
			keyName = ch.KeyName
			priv, err = ms.ks.LoadPrivateKey(keyName)
		}
		if err != nil {
			log.Printf("[master] cannot sign challenge for %s: private key %q not loaded", env.From, keyName)
			return
		}
		rawCh, err := base64.StdEncoding.DecodeString(ch.Challenge)
		if err != nil {
			return
		}
		ecdhPriv, ecdhPub, err := crypto.GenerateECDHKey()
		if err != nil {
			return
		}
		transcript := crypto.BuildAuthTranscript(rawCh, ch.AgentECDHPub, ecdhPub, ms.cfg.MasterID)
		sig, err := crypto.SignChallenge(priv, transcript)
		if err != nil {
			return
		}

		ms.mu.Lock()
		ms.pendingECDH[ch.ChallengeID] = pendingMasterECDH{Priv: ecdhPriv, Pub: ch.AgentECDHPub, Ch: rawCh}
		ms.mu.Unlock()

		fp := crypto.PublicKeyFingerprint(&priv.PublicKey)
		resp, _ := protocol.MakeEnvelope("auth_response", ms.cfg.MasterID, env.From, env.Room, protocol.AuthResponse{
			ChallengeID:   ch.ChallengeID,
			KeyName:       keyName,
			Fingerprint:   fp,
			MasterECDHPub: ecdhPub,
			Signature:     sig,
		})
		_ = conn.WriteText(resp)

	case "auth_result":
		var res protocol.AuthResult
		if err := json.Unmarshal(env.Payload, &res); err != nil {
			return
		}
		if res.OK && res.SessionID != "" {
			ms.mu.Lock()
			pend, ok := ms.pendingECDH[res.ChallengeID]
			delete(ms.pendingECDH, res.ChallengeID)
			if ok {
				if aead, err := crypto.DeriveAESGCMKey(pend.Priv, pend.Pub, pend.Ch); err == nil {
					ms.agentSess[env.From] = &agentSession{
						SessionID: res.SessionID,
						Role:      res.Role,
						AEAD:      aead,
						Conn:      conn,
					}
					log.Printf("[master] E2EE AES-256-GCM session active with %s (role=%s)", env.From, res.Role)
				}
			}
			ms.mu.Unlock()
		}
		ms.broadcastUI("auth_result", map[string]interface{}{
			"agent_id": env.From,
			"ok":       res.OK,
			"role":     res.Role,
			"message":  res.Message,
		})

	case "encrypted":
		var pkt protocol.EncryptedPacket
		if err := json.Unmarshal(env.Payload, &pkt); err != nil {
			return
		}
		ms.mu.Lock()
		sess, ok := ms.agentSess[env.From]
		if !ok || sess.SessionID != pkt.SessionID || pkt.Seq <= sess.RecvSeq {
			ms.mu.Unlock()
			return
		}
		plain, err := crypto.OpenMessage(sess.AEAD, 2, pkt.Seq, pkt.CiphertextB64)
		if err != nil {
			ms.mu.Unlock()
			return
		}
		sess.RecvSeq = pkt.Seq
		ms.mu.Unlock()

		switch pkt.InnerType {
		case "frame", "screenshot":
			var fr protocol.ScreenFrame
			if err := json.Unmarshal(plain, &fr); err == nil {
				if pkt.InnerType == "frame" {
					ms.mu.Lock()
					ms.frames[fr.AgentID] = &fr
					ms.mu.Unlock()
					go func(c *ws.Conn, mID, toID, rID string, ts int64) {
						ack, _ := protocol.MakeEnvelope("frame_ack", mID, toID, rID, map[string]int64{"ts": ts})
						_ = c.WriteText(ack)
					}(conn, ms.cfg.MasterID, env.From, env.Room, fr.Timestamp)
				}
				ms.broadcastUI(pkt.InnerType, fr)
			}
		case "collected_file":
			var cf protocol.CollectedFile
			if err := json.Unmarshal(plain, &cf); err == nil {
				ms.broadcastUI("collected_file", cf)
			}
		case "permission_request":
			var pr protocol.PermissionRequest
			if err := json.Unmarshal(plain, &pr); err == nil {
				ms.mu.Lock()
				ms.permRequests[pr.RequestID] = pr
				ms.mu.Unlock()
				ms.broadcastUI("permission_request", pr)
				log.Printf("[audit] permission_request from %s (%s): action=%s", pr.Hostname, pr.AgentID, pr.Action)
			}
		}
	}
}

func (ms *masterServer) startReaperLoop() {
	go func() {
		defer func() { _ = recover() }()
		for range time.Tick(5 * time.Second) {
			now := time.Now()
			ms.mu.Lock()
			for id, a := range ms.agents {
				if a.Online && now.Sub(ms.lastSeenAt[id]) > 20*time.Second {
					a.Online = false
					delete(ms.agentSess, id)
					delete(ms.frames, id)
					ms.broadcastUI("agent_update", *a)
				}
			}
			ms.mu.Unlock()
		}
	}()
}

func (ms *masterServer) startDemoLoop() {
	ms.demoMu.Lock()
	if ms.demoRunning {
		ms.demoMu.Unlock()
		return
	}
	ms.demoRunning = true
	ms.demoMu.Unlock()

	go func() {
		defer func() {
			_ = recover()
			ms.demoMu.Lock()
			ms.demoRunning = false
			ms.demoMu.Unlock()
		}()
		ticker := time.NewTicker(125 * time.Millisecond)
		defer ticker.Stop()
		var lastHash uint64
		for range ticker.C {
			ms.demoMu.Lock()
			var ids []string
			for id := range ms.demoTargets {
				ids = append(ids, id)
			}
			ms.demoMu.Unlock()
			if len(ids) == 0 {
				return
			}
			jpegBytes, w, h, newHash, changed, err := win32.CaptureScreenJPEGIfChanged(58, 1280, lastHash, false)
			if err == nil && changed && len(jpegBytes) > 0 {
				lastHash = newHash
				df := protocol.DemoFrame{
					Mode:      "fullscreen",
					Width:     w,
					Height:    h,
					DataB64:   base64.StdEncoding.EncodeToString(jpegBytes),
					Timestamp: time.Now().UnixMilli(),
				}
				for _, id := range ids {
					_ = ms.sendToAgent(id, "demo_frame", df)
				}
			}
		}
	}()
}

func localRelayHealthy(port int) bool {
	cl := &http.Client{Timeout: 400 * time.Millisecond}
	resp, err := cl.Get(fmt.Sprintf("http://127.0.0.1:%d/health", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var m map[string]interface{}
	if json.NewDecoder(resp.Body).Decode(&m) != nil {
		return false
	}
	p, _ := m["product"].(string)
	return p == "AMURAN Monitor Relay"
}

func (ms *masterServer) startRelayLoop() {
	go func() {
		for {
			ms.mu.RLock()
			relayURL := ms.cfg.RelayURL
			masterID := ms.cfg.MasterID
			customRoom := ms.cfg.RoomID
			ms.mu.RUnlock()
			room := ms.effectiveRoomID()
			roomSec := ms.effectiveRoomSecret()

			dialBase := relayURL
			localOK := localRelayHealthy(8443)
			if customRoom == "" && localOK {
				// Primary Master hosts amuran-relay locally on :8443; always bypass hairpinning through Cloudflare/NAT/own Tailscale IP
				if dialBase == "" || strings.Contains(dialBase, ".trycloudflare.com") {
					dialBase = "ws://127.0.0.1:8443"
				} else if tsIP := detectLocalTailscaleIP(); tsIP != "" && strings.Contains(dialBase, tsIP) {
					dialBase = "ws://127.0.0.1:8443"
				}
			}
			if dialBase == "" {
				if localOK {
					dialBase = "ws://127.0.0.1:8443"
				} else {
					time.Sleep(1 * time.Second)
					continue
				}
			}

			query := "/ws/master?room=" + room + "&id=" + masterID
			if roomSec != "" {
				query += "&admit=" + crypto.ComputeRoomAdmitTag(roomSec, room)
			}
			wsURL := strings.TrimRight(dialBase, "/") + query
			c, err := ws.DialTimeout(wsURL, 4*time.Second)
			if err != nil && customRoom == "" && dialBase != "ws://127.0.0.1:8443" && localRelayHealthy(8443) {
				// Fallback to local relay on Primary Master so Master stays online even across Wi-Fi switches
				wsURL = "ws://127.0.0.1:8443" + query
				c, err = ws.DialTimeout(wsURL, 2*time.Second)
			}
			if err != nil {
				time.Sleep(1500 * time.Millisecond)
				continue
			}
			ms.mu.Lock()
			ms.relayConn = c
			ms.mu.Unlock()
			log.Printf("[amuran-master] connected to WAN relay: %s", wsURL)
			ms.broadcastUI("relay_status", map[string]interface{}{"connected": true, "url": relayURL, "room": room})

			done := make(chan struct{})
			go func(conn *ws.Conn) {
				t := time.NewTicker(5 * time.Second)
				defer t.Stop()
				for {
					select {
					case <-done:
						return
					case <-t.C:
						if err := conn.WritePing(); err != nil {
							_ = conn.Close()
							return
						}
					}
				}
			}(c)

			for {
				_ = c.SetReadDeadline(time.Now().Add(18 * time.Second))
				_, msg, err := c.ReadMessage()
				if err != nil {
					break
				}
				ms.handleIncomingEnvelope(c, msg)
			}
			close(done)

			ms.mu.Lock()
			if ms.relayConn == c {
				ms.relayConn = nil
			}
			ms.mu.Unlock()
			_ = c.Close()
			ms.broadcastUI("relay_status", map[string]interface{}{"connected": false, "url": relayURL, "room": room})
			time.Sleep(300 * time.Millisecond)
		}
	}()
}

func (ms *masterServer) connectLANComputer(comp ComputerEntry) {
	port := comp.Port
	if port == 0 {
		port = 12100
	}
	ms.mu.Lock()
	if isNonLoopbackIP(comp.Host) {
		for existID, existInfo := range ms.agents {
			if existInfo != nil && (existInfo.LocalIP == comp.Host || existInfo.TailscaleIP == comp.Host) {
				if existInfo.Online && (ms.lanConns[existID] != nil || ms.agentSess[existID] != nil) {
					comp.ID = existID
					ms.lanWanted[existID] = comp
					ms.mu.Unlock()
					return
				}
			}
		}
	}
	ms.lanWanted[comp.ID] = comp
	if ms.lanLoops[comp.ID] {
		ms.mu.Unlock()
		return
	}
	ms.lanLoops[comp.ID] = true
	ms.mu.Unlock()

	go func() {
		defer func() {
			ms.mu.Lock()
			delete(ms.lanLoops, comp.ID)
			ms.mu.Unlock()
		}()
		for {
			ms.mu.RLock()
			cur, wanted := ms.lanWanted[comp.ID]
			ms.mu.RUnlock()
			if !wanted {
				return
			}
			p := cur.Port
			if p == 0 {
				p = 12100
			}
			url := fmt.Sprintf("ws://%s:%d/ws", cur.Host, p)
			c, err := ws.DialTimeout(url, 3*time.Second)
			if err != nil {
				time.Sleep(1200 * time.Millisecond)
				continue
			}

			ms.mu.Lock()
			ms.lanConns[comp.ID] = c
			ms.mu.Unlock()

			req, _ := protocol.MakeEnvelope("auth_request", ms.cfg.MasterID, comp.ID, "", nil)
			_ = c.WriteText(req)

			for {
				_ = c.SetReadDeadline(time.Now().Add(35 * time.Second))
				_, msg, err := c.ReadMessage()
				if err != nil {
					break
				}
				ms.handleIncomingEnvelope(c, msg)
			}

			ms.mu.Lock()
			delete(ms.lanConns, comp.ID)
			delete(ms.agentSess, comp.ID)
			if a, ok := ms.agents[comp.ID]; ok {
				a.Online = false
				ms.broadcastUI("agent_update", *a)
			}
			ms.mu.Unlock()
			_ = c.Close()

			time.Sleep(2 * time.Second)
		}
	}()
}

func (ms *masterServer) sendToAgent(agentID string, innerType string, payload interface{}) error {
	plain, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	ms.mu.Lock()
	sess, ok := ms.agentSess[agentID]
	if !ok {
		ms.mu.Unlock()
		return fmt.Errorf("agent %s is not E2EE authenticated yet", agentID)
	}
	sess.SendSeq++
	seq := sess.SendSeq
	ct, err := crypto.SealMessage(sess.AEAD, 1, seq, plain)
	conn := sess.Conn
	if conn == nil {
		conn = ms.relayConn
	}
	ms.mu.Unlock()
	if err != nil {
		return err
	}
	b, err := protocol.MakeEnvelope("encrypted", ms.cfg.MasterID, agentID, ms.effectiveRoomID(), protocol.EncryptedPacket{
		SessionID:     sess.SessionID,
		Seq:           seq,
		InnerType:     innerType,
		CiphertextB64: ct,
	})
	if err != nil {
		return err
	}
	if conn != nil {
		return conn.WriteText(b)
	}
	return fmt.Errorf("no active transport to agent %s", agentID)
}

func scanLANAgents() []map[string]interface{} {
	pc, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return nil
	}
	defer pc.Close()
	bcast, _ := net.ResolveUDPAddr("udp4", "255.255.255.255:12101")
	_, _ = pc.WriteTo([]byte("AMURAN_DISCOVER"), bcast)
	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, _ := iface.Addrs()
			for _, a := range addrs {
				ipNet, ok := a.(*net.IPNet)
				if !ok {
					continue
				}
				ip4 := ipNet.IP.To4()
				if ip4 == nil || len(ipNet.Mask) != 4 {
					continue
				}
				bIP := make(net.IP, 4)
				for i := 0; i < 4; i++ {
					bIP[i] = ip4[i] | ^ipNet.Mask[i]
				}
				if dst, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:12101", bIP.String())); err == nil {
					_, _ = pc.WriteTo([]byte("AMURAN_DISCOVER"), dst)
				}
				// Unicast sweep across /24 so Student PCs are still found if router drops UDP broadcast
				if !(ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127) {
					baseIP := ip4.Mask(net.CIDRMask(24, 32))
					for hostIdx := 1; hostIdx <= 254; hostIdx++ {
						if byte(hostIdx) == ip4[3] {
							continue
						}
						targetIP := fmt.Sprintf("%d.%d.%d.%d:12101", baseIP[0], baseIP[1], baseIP[2], hostIdx)
						if dst, err := net.ResolveUDPAddr("udp4", targetIP); err == nil {
							_, _ = pc.WriteTo([]byte("AMURAN_DISCOVER"), dst)
						}
					}
				}
			}
		}
	}
	_ = pc.SetReadDeadline(time.Now().Add(1400 * time.Millisecond))

	var found []map[string]interface{}
	seen := map[string]bool{}
	buf := make([]byte, 2048)
	for {
		n, addr, err := pc.ReadFrom(buf)
		if err != nil {
			break
		}
		var b protocol.DiscoveryBeacon
		if err := json.Unmarshal(buf[:n], &b); err == nil && b.AgentID != "" && !seen[b.AgentID] {
			seen[b.AgentID] = true
			host, _, _ := net.SplitHostPort(addr.String())
			found = append(found, map[string]interface{}{
				"agent_id":    b.AgentID,
				"hostname":    b.Hostname,
				"username":    b.Username,
				"location":    b.Location,
				"host":        host,
				"port":        b.Port,
				"mac":         b.MAC,
				"fingerprint": b.Fingerprint,
			})
		}
	}
	return found
}

func ensureLocalBothAgent(agentPort int) error {
	if agentPort == 0 {
		agentPort = 12100
	}
	cl := &http.Client{Timeout: 600 * time.Millisecond}
	healthURL := fmt.Sprintf("http://127.0.0.1:%d/health", agentPort)
	if r, err := cl.Get(healthURL); err == nil {
		_ = r.Body.Close()
		return nil
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	agentExe := filepath.Join(filepath.Dir(self), "amuran-agent.exe")
	if _, err := os.Stat(agentExe); err != nil {
		return fmt.Errorf("amuran-agent.exe not found next to master: %w", err)
	}
	args := []string{"--background", "--resume", "--no-prompt", "--role", "both"}
	if agentPort != 12100 {
		args = append(args, "--listen", fmt.Sprintf(":%d", agentPort))
	}
	if err := win32.LaunchHiddenDetached(agentExe, args...); err != nil {
		return err
	}
	for i := 0; i < 24; i++ {
		if r, err := cl.Get(healthURL); err == nil {
			_ = r.Body.Close()
			return nil
		}
		time.Sleep(150 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for local student agent on port %d", agentPort)
}

func detectLocalTailscaleIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			if ipNet, ok := a.(*net.IPNet); ok && ipNet.IP.To4() != nil {
				ip4 := ipNet.IP.To4()
				if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
					return ipNet.IP.String()
				}
			}
		}
	}
	return ""
}

func sendWOL(macStr string) error {
	hw, err := net.ParseMAC(strings.ReplaceAll(macStr, "-", ":"))
	if err != nil {
		return err
	}
	var pkt [102]byte
	for i := 0; i < 6; i++ {
		pkt[i] = 0xFF
	}
	for i := 0; i < 16; i++ {
		copy(pkt[6+i*6:], hw)
	}
	conn, err := net.Dial("udp", "255.255.255.255:9")
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Write(pkt[:])
	return err
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func detectMasterInstallRole(uiDir string) string {
	candidates := []string{}
	if uiDir != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(uiDir), "config", "install-role.json"))
	}
	if exe, err := os.Executable(); err == nil {
		d := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(d, "config", "install-role.json"),
			filepath.Join(filepath.Dir(d), "config", "install-role.json"),
		)
	}
	for _, p := range candidates {
		if b, err := os.ReadFile(p); err == nil {
			var doc struct {
				Role string `json:"role"`
			}
			if json.Unmarshal(b, &doc) == nil && (doc.Role == "master" || doc.Role == "both" || doc.Role == "student") {
				return doc.Role
			}
		}
	}
	return "master"
}

func main() {
	debug.SetGCPercent(50)
	debug.SetMemoryLimit(96 << 20)
	listen := flag.String("listen", ":8080", "Master Web UI & API listen address")
	uiDir := flag.String("ui-dir", "", "Path to UI directory")
	flag.Parse()

	ks := crypto.NewKeyStore(crypto.DefaultKeyStoreDir())
	home, _ := os.UserHomeDir()
	cfgPath := filepath.Join(home, ".amuran-monitor", "master-config.json")
	ms := newMasterServer(ks, cfgPath)
	ms.installRole = detectMasterInstallRole(*uiDir)
	go win32.OpenAMURANFirewallPorts()
	ms.startRelayLoop()
	ms.startReaperLoop()

	for _, comp := range ms.cfg.Computers {
		ms.connectLANComputer(comp)
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		ms.mu.RLock()
		cfgCopy := ms.cfg
		relayConn := (ms.relayConn != nil)
		sessCount := len(ms.agentSess)
		ms.mu.RUnlock()

		_, realVeyonErr := os.Stat(crypto.RealVeyonSystemKeyDir())
		writeJSON(w, 200, map[string]interface{}{
			"product":                "AMURAN Monitor",
			"version":                "3.1.0",
			"developer":              "BK",
			"install_role":           ms.installRole,
			"default_agent_port":     cfgCopy.DefaultAgentPort,
			"default_location":       cfgCopy.DefaultLocation,
			"default_network_mode":   cfgCopy.DefaultNetworkMode,
			"preferred_transport":    cfgCopy.PreferredTransport,
			"master_id":              cfgCopy.MasterID,
			"active_key":             cfgCopy.ActiveKey,
			"active_fingerprint":     ms.activeFingerprint(),
			"room_id":                ms.effectiveRoomID(),
			"room_secret_configured": ms.effectiveRoomSecret() != "",
			"relay_url":              cfgCopy.RelayURL,
			"relay_connected":        relayConn,
			"tailscale_ip":           detectLocalTailscaleIP(),
			"keystore_dir":           ks.BaseDir,
			"real_veyon_keys_dir":    crypto.RealVeyonSystemKeyDir(),
			"real_veyon_detected":    realVeyonErr == nil,
			"e2ee_sessions":          sessCount,
		})
	})

	mux.HandleFunc("/api/security/audit", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]interface{}{
			"developer": "BK",
			"controls": []map[string]string{
				{"control": "Identity & Key Auth", "detail": "RSA-4096 PKCS#1 v1.5 SHA-256 + 128-byte random challenge", "status": "enforced"},
				{"control": "Forward Secrecy & E2EE", "detail": "Ephemeral ECDH P-256 + AES-256-GCM AEAD per Master-Agent session", "status": "enforced"},
				{"control": "Anti-Replay & Anti-MITM", "detail": "Signed auth transcript + strictly monotonic uint64 sequence nonces", "status": "enforced"},
				{"control": "Fail-Closed Agent", "detail": "0 frames streamed & 0 commands accepted without verified RSA key", "status": "enforced"},
				{"control": "Brute-Force Lockout", "detail": "60s peer lockout after 3 failed RSA auth signatures", "status": "enforced"},
				{"control": "Dual / Co-Master Access", "detail": "Independent E2EE sessions for Primary Master + Co-Master", "status": "supported"},
				{"control": "Malware/Trojan Upload Filter", "detail": "Path traversal sanitization + executable extension blocklist (.exe/.bat/.ps1/.dll)", "status": "enforced"},
			},
		})
	})

	mux.HandleFunc("/api/keys", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			keys, err := ks.ListKeys()
			if err != nil {
				writeJSON(w, 500, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, 200, map[string]interface{}{"keys": keys, "active_key": ms.cfg.ActiveKey})
		case "DELETE":
			name := r.URL.Query().Get("name")
			kt := r.URL.Query().Get("type")
			if err := ks.DeleteKey(name, kt); err != nil {
				writeJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, 200, map[string]bool{"ok": true})
		}
	})

	type onboardingCreateReq struct {
		KeyName            string `json:"key_name"`
		CoMasterName       string `json:"comaster_name"`
		CoMasterPEM        string `json:"comaster_pem"`
		RelayURL           string `json:"relay_url"`
		MasterHost         string `json:"master_host"`
		MasterPort         int    `json:"master_port"`
		TailscaleIP        string `json:"tailscale_ip"`
		Location           string `json:"location"`
		NetworkMode        string `json:"network_mode"`
		PreferredTransport string `json:"preferred_transport"`
		Format             string `json:"format"` // "amuran" (default, .amuranauth) or "veyon" (.veyonauth)
		ImportPassword     string `json:"import_password"`
	}

	buildOnboardingDoc := func(body onboardingCreateReq) (*crypto.OnboardingDocument, string, error) {
		ms.mu.RLock()
		activeKey := ms.cfg.ActiveKey
		cfgRelay := ms.cfg.RelayURL
		cfgTransport := ms.cfg.PreferredTransport
		ms.mu.RUnlock()

		if body.KeyName == "" {
			body.KeyName = activeKey
		}
		if body.RelayURL == "" {
			body.RelayURL = cfgRelay
		}
		if body.TailscaleIP == "" {
			body.TailscaleIP = detectLocalTailscaleIP()
		}
		if body.NetworkMode != "lan_only" {
			body.NetworkMode = "auto"
		}
		if body.PreferredTransport == "" {
			body.PreferredTransport = cfgTransport
		}
		if body.PreferredTransport == "" {
			body.PreferredTransport = "auto"
		}
		var coMasters []crypto.AuthorizedMaster
		if body.CoMasterPEM != "" {
			cmName := body.CoMasterName
			if cmName == "" {
				cmName = "co-master"
			}
			coMasters = append(coMasters, crypto.AuthorizedMaster{
				KeyName:      cmName,
				Role:         "co_master",
				PublicKeyPEM: body.CoMasterPEM,
			})
		} else if body.CoMasterName != "" {
			if pubBytes, _, err := ks.ExportPEM(body.CoMasterName, "public"); err == nil {
				coMasters = append(coMasters, crypto.AuthorizedMaster{
					KeyName:      body.CoMasterName,
					Role:         "co_master",
					PublicKeyPEM: string(pubBytes),
				})
			}
		}

		veyonCompat := strings.EqualFold(body.Format, "veyon")
		ext := "amuranauth"
		if veyonCompat {
			ext = "veyonauth"
		}
		doc, err := ks.CreateOnboardingDocumentWithOptions(crypto.OnboardingOptions{
			KeyName:            body.KeyName,
			RelayURL:           body.RelayURL,
			MasterHost:         body.MasterHost,
			MasterPort:         body.MasterPort,
			TailscaleIP:        body.TailscaleIP,
			Location:           body.Location,
			NetworkMode:        body.NetworkMode,
			PreferredTransport: body.PreferredTransport,
			ImportPassword:     body.ImportPassword,
			VeyonCompat:        veyonCompat,
			CoMasters:          coMasters,
		})
		return doc, ext, err
	}

	type masterBundleCreateReq struct {
		KeyName     string `json:"key_name"`
		RelayURL    string `json:"relay_url"`
		MasterHost  string `json:"master_host"`
		TailscaleIP string `json:"tailscale_ip"`
		Location    string `json:"location"`
		Password    string `json:"password"`
	}

	buildMasterBundleDoc := func(body masterBundleCreateReq) (*crypto.MasterBundleDocument, error) {
		ms.mu.RLock()
		activeKey := ms.cfg.ActiveKey
		cfgRelay := ms.cfg.RelayURL
		ms.mu.RUnlock()

		if body.KeyName == "" {
			body.KeyName = activeKey
		}
		if body.RelayURL == "" {
			body.RelayURL = cfgRelay
		}
		if body.TailscaleIP == "" {
			body.TailscaleIP = detectLocalTailscaleIP()
		}
		return ks.CreateMasterBundleDocument(crypto.MasterBundleOptions{
			KeyName:     body.KeyName,
			RelayURL:    body.RelayURL,
			MasterHost:  body.MasterHost,
			TailscaleIP: body.TailscaleIP,
			Location:    body.Location,
			Password:    body.Password,
		})
	}

	mux.HandleFunc("/api/keys/generate", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name               string `json:"name"`
			SaveDialog         bool   `json:"save_dialog"`
			RelayURL           string `json:"relay_url"`
			MasterHost         string `json:"master_host"`
			MasterPort         int    `json:"master_port"`
			Location           string `json:"location"`
			NetworkMode        string `json:"network_mode"`
			PreferredTransport string `json:"preferred_transport"`
			Format             string `json:"format"`
			ImportPassword     string `json:"import_password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		priv, pub, err := ks.GenerateKeyPair(body.Name)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		_, _ = ks.EnsureRoomSecret(priv.Name)
		ms.mu.Lock()
		ms.cfg.ActiveKey = priv.Name
		ms.mu.Unlock()
		ms.saveConfig()
		ms.restartRelay()

		resp := map[string]interface{}{"private": priv, "public": pub}
		if body.SaveDialog {
			doc, ext, docErr := buildOnboardingDoc(onboardingCreateReq{
				KeyName:            priv.Name,
				RelayURL:           body.RelayURL,
				MasterHost:         body.MasterHost,
				MasterPort:         body.MasterPort,
				Location:           body.Location,
				NetworkMode:        body.NetworkMode,
				PreferredTransport: body.PreferredTransport,
				Format:             body.Format,
				ImportPassword:     body.ImportPassword,
			})
			if docErr == nil {
				defaultFile := priv.Name + "." + ext
				filterDesc := "AMURAN Auth File (*.amuranauth)"
				filterPat := "*.amuranauth"
				if ext == "veyonauth" {
					filterDesc = "Veyon Compatibility Auth (*.veyonauth)"
					filterPat = "*.veyonauth"
				}
				savePath, dlgErr := win32.SaveFileDialog("Save Generated Master Onboarding Key", defaultFile, filterDesc, filterPat, ext)
				if dlgErr == nil && savePath != "" {
					docBytes, _ := json.MarshalIndent(doc, "", "  ")
					if wErr := os.WriteFile(savePath, docBytes, 0600); wErr == nil {
						resp["saved_path"] = savePath
					} else {
						resp["save_error"] = wErr.Error()
					}
				} else {
					resp["save_canceled"] = true
				}
			}
		}
		writeJSON(w, 200, resp)
	})

	mux.HandleFunc("/api/keys/import", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name    string `json:"name"`
			PEMData string `json:"pem_data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		info, err := ks.ImportPEM(body.Name, []byte(body.PEMData), true)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if info.Type == "private" {
			ms.mu.Lock()
			ms.cfg.ActiveKey = info.Name
			ms.mu.Unlock()
			ms.saveConfig()
			ms.restartRelay()
		}
		writeJSON(w, 200, info)
	})

	mux.HandleFunc("/api/keys/import-system", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		imported, err := ks.ImportFromRealVeyon(crypto.RealVeyonSystemKeyDir())
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		for _, k := range imported {
			if k.Type == "private" {
				ms.mu.Lock()
				ms.cfg.ActiveKey = k.Name
				ms.mu.Unlock()
				ms.saveConfig()
				ms.restartRelay()
				break
			}
		}
		writeJSON(w, 200, map[string]interface{}{"imported": imported})
	})

	mux.HandleFunc("/api/keys/active", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		ms.mu.Lock()
		ms.cfg.ActiveKey = body.Name
		ms.mu.Unlock()
		ms.saveConfig()
		ms.restartRelay()
		writeJSON(w, 200, map[string]string{"active_key": body.Name})
	})

	mux.HandleFunc("/api/keys/export", func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("name")
		kt := r.URL.Query().Get("type")
		data, fname, err := ks.ExportPEM(name, kt)
		if err != nil {
			writeJSON(w, 404, map[string]string{"error": err.Error()})
			return
		}
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", fname))
		w.Header().Set("Content-Type", "application/x-pem-file")
		_, _ = w.Write(data)
	})

	mux.HandleFunc("/api/onboarding/create", func(w http.ResponseWriter, r *http.Request) {
		var body onboardingCreateReq
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		doc, _, err := buildOnboardingDoc(body)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, doc)
	})

	mux.HandleFunc("/api/onboarding/save-as", func(w http.ResponseWriter, r *http.Request) {
		var body onboardingCreateReq
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		doc, ext, err := buildOnboardingDoc(body)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		defaultFile := doc.KeyName + "." + ext
		filterDesc := "AMURAN Auth File (*.amuranauth)"
		filterPat := "*.amuranauth"
		if ext == "veyonauth" {
			filterDesc = "Veyon Compatibility Auth (*.veyonauth)"
			filterPat = "*.veyonauth"
		}
		savePath, dlgErr := win32.SaveFileDialog("Save AMURAN Student Onboarding File", defaultFile, filterDesc, filterPat, ext)
		if dlgErr != nil || savePath == "" {
			writeJSON(w, 200, map[string]interface{}{"ok": false, "canceled": true})
			return
		}
		docBytes, _ := json.MarshalIndent(doc, "", "  ")
		if err := os.WriteFile(savePath, docBytes, 0600); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "path": savePath, "format": doc.Format})
	})

	mux.HandleFunc("/api/master-bundle/create", func(w http.ResponseWriter, r *http.Request) {
		var body masterBundleCreateReq
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		doc, err := buildMasterBundleDoc(body)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, doc)
	})

	mux.HandleFunc("/api/master-bundle/save-as", func(w http.ResponseWriter, r *http.Request) {
		var body masterBundleCreateReq
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		doc, err := buildMasterBundleDoc(body)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		defaultFile := doc.KeyName + ".amuranmaster"
		savePath, dlgErr := win32.SaveFileDialog("Export AMURAN Android View-Only Master Bundle", defaultFile, "AMURAN Master Bundle (*.amuranmaster)", "*.amuranmaster", "amuranmaster")
		if dlgErr != nil || savePath == "" {
			writeJSON(w, 200, map[string]interface{}{"ok": false, "canceled": true})
			return
		}
		docBytes, _ := json.MarshalIndent(doc, "", "  ")
		if err := os.WriteFile(savePath, docBytes, 0600); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "path": savePath, "format": doc.Format})
	})

	mux.HandleFunc("/api/room/credentials", func(w http.ResponseWriter, r *http.Request) {
		ms.mu.RLock()
		relayURL := ms.cfg.RelayURL
		activeKey := ms.cfg.ActiveKey
		ms.mu.RUnlock()
		writeJSON(w, 200, map[string]interface{}{
			"room_id":     ms.effectiveRoomID(),
			"room_secret": ms.effectiveRoomSecret(),
			"relay_url":   relayURL,
			"active_key":  activeKey,
		})
	})

	mux.HandleFunc("/api/transport/status", func(w http.ResponseWriter, r *http.Request) {
		tsInst, tsExe, tsIP := win32.DetectTailscale()
		cfInst, cfExe := win32.DetectCloudflared()
		cfURL := win32.GetActiveCloudflaredURL(20241)
		writeJSON(w, 200, map[string]interface{}{
			"tailscale_installed":   tsInst,
			"tailscale_exe":         tsExe,
			"tailscale_ip":          tsIP,
			"cloudflared_installed": cfInst,
			"cloudflared_exe":       cfExe,
			"cloudflared_url":       cfURL,
		})
	})

	mux.HandleFunc("/api/transport/tailscale", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			writeJSON(w, 405, map[string]string{"error": "POST required"})
			return
		}
		var body struct {
			ConfirmPermission bool `json:"confirm_permission"`
			UseNativePrompt   bool `json:"use_native_prompt"`
			AutoApply         *bool `json:"auto_apply"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		confirmed := body.ConfirmPermission
		if body.UseNativePrompt && !confirmed {
			confirmed = win32.ConfirmPrompt(
				"AMURAN Monitor - Tailscale Setup Permission",
				"Allow AMURAN Monitor to install Tailscale (if not installed), open required firewall ports (8443/12100/12101), and connect this PC for cross-ISP monitoring?",
			)
		}
		if !confirmed {
			writeJSON(w, 403, map[string]interface{}{"ok": false, "error": "Explicit user permission is required before installing or connecting Tailscale"})
			return
		}
		inst, exePath, _ := win32.DetectTailscale()
		if !inst {
			var err error
			exePath, err = win32.InstallWingetPackage("Tailscale.Tailscale")
			if err != nil {
				writeJSON(w, 500, map[string]interface{}{"ok": false, "error": "Tailscale install failed: " + err.Error()})
				return
			}
		}
		win32.OpenAMURANFirewallPorts()
		ip, loginURL, err := win32.EnsureTailscaleConnected(exePath)
		if err != nil {
			writeJSON(w, 500, map[string]interface{}{"ok": false, "error": err.Error(), "login_url": loginURL})
			return
		}
		relayURL := ""
		if ip != "" {
			relayURL = "ws://" + ip + ":8443"
			autoApply := body.AutoApply == nil || *body.AutoApply
			if autoApply {
				ms.mu.Lock()
				ms.cfg.RelayURL = relayURL
				ms.cfg.PreferredTransport = "tailscale"
				ms.mu.Unlock()
				ms.saveConfig()
				ms.restartRelay()
			}
		}
		writeJSON(w, 200, map[string]interface{}{
			"ok":         true,
			"ip":         ip,
			"login_url":  loginURL,
			"relay_url":  relayURL,
			"needs_auth": loginURL != "" && ip == "",
		})
	})

	mux.HandleFunc("/api/transport/cloudflare", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			writeJSON(w, 405, map[string]string{"error": "POST required"})
			return
		}
		var body struct {
			ConfirmPermission bool  `json:"confirm_permission"`
			UseNativePrompt   bool  `json:"use_native_prompt"`
			AutoApply         *bool `json:"auto_apply"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		confirmed := body.ConfirmPermission
		if body.UseNativePrompt && !confirmed {
			confirmed = win32.ConfirmPrompt(
				"AMURAN Monitor - Cloudflare Tunnel Permission",
				"Allow AMURAN Monitor to install cloudflared (if not installed) and start a private Cloudflare HTTPS/HTTP2 tunnel for your AMURAN Relay (port 8443)?",
			)
		}
		if !confirmed {
			writeJSON(w, 403, map[string]interface{}{"ok": false, "error": "Explicit user permission is required before installing or starting Cloudflare Tunnel"})
			return
		}
		inst, exePath := win32.DetectCloudflared()
		if !inst {
			var err error
			exePath, err = win32.InstallWingetPackage("Cloudflare.cloudflared")
			if err != nil {
				writeJSON(w, 500, map[string]interface{}{"ok": false, "error": "cloudflared install failed: " + err.Error()})
				return
			}
		}
		win32.OpenAMURANFirewallPorts()
		relayURL, err := win32.StartCloudflaredTunnel(exePath, 20241, 8443)
		if err != nil {
			writeJSON(w, 500, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		autoApply := body.AutoApply == nil || *body.AutoApply
		if autoApply && relayURL != "" {
			ms.mu.Lock()
			ms.cfg.RelayURL = relayURL
			ms.cfg.PreferredTransport = "cloudflare"
			ms.mu.Unlock()
			ms.saveConfig()
			ms.restartRelay()
		}
		writeJSON(w, 200, map[string]interface{}{
			"ok":        true,
			"relay_url": relayURL,
		})
	})

	mux.HandleFunc("/api/permissions", func(w http.ResponseWriter, r *http.Request) {
		ms.mu.RLock()
		defer ms.mu.RUnlock()
		var list []protocol.PermissionRequest
		for _, pr := range ms.permRequests {
			list = append(list, pr)
		}
		writeJSON(w, 200, map[string]interface{}{"requests": list})
	})

	mux.HandleFunc("/api/permission", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			writeJSON(w, 405, map[string]string{"error": "POST required"})
			return
		}
		var body struct {
			AgentID   string `json:"agent_id"`
			RequestID string `json:"request_id"`
			Approved  bool   `json:"approved"`
			Reason    string `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if body.AgentID == "" || body.RequestID == "" {
			writeJSON(w, 400, map[string]string{"error": "agent_id and request_id are required"})
			return
		}
		cmd := protocol.FeatureCommand{
			FeatureUID: protocol.FeatureApprovePermission,
			Action:     "start",
			Arguments: map[string]interface{}{
				"request_id": body.RequestID,
				"approved":   body.Approved,
				"reason":     body.Reason,
			},
		}
		if err := ms.sendToAgent(body.AgentID, "feature", cmd); err != nil {
			writeJSON(w, 404, map[string]string{"error": err.Error()})
			return
		}
		ms.mu.Lock()
		delete(ms.permRequests, body.RequestID)
		ms.mu.Unlock()
		ms.broadcastUI("permission_resolved", map[string]interface{}{
			"request_id": body.RequestID,
			"agent_id":   body.AgentID,
			"approved":   body.Approved,
		})
		writeJSON(w, 200, map[string]interface{}{"ok": true, "approved": body.Approved})
	})

	mux.HandleFunc("/api/config/relay", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			RelayURL           string `json:"relay_url"`
			RoomID             string `json:"room_id"`
			RoomSecret         string `json:"room_secret"`
			PreferredTransport string `json:"preferred_transport"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		activeFP := ms.activeFingerprint()
		ms.mu.Lock()
		if body.RelayURL != "" {
			ms.cfg.RelayURL = body.RelayURL
		}
		if body.RoomID == activeFP {
			ms.cfg.RoomID = ""
		} else {
			ms.cfg.RoomID = body.RoomID
		}
		if body.RoomSecret != "" {
			ms.cfg.RoomSecret = body.RoomSecret
		}
		if body.PreferredTransport != "" {
			ms.cfg.PreferredTransport = body.PreferredTransport
		}
		relayOut := ms.cfg.RelayURL
		ms.mu.Unlock()
		ms.saveConfig()
		ms.restartRelay()
		writeJSON(w, 200, map[string]string{"relay_url": relayOut, "room_id": ms.effectiveRoomID()})
	})

	mux.HandleFunc("/api/config/defaults", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			MasterID           string `json:"master_id"`
			DefaultAgentPort   int    `json:"default_agent_port"`
			DefaultLocation    string `json:"default_location"`
			DefaultNetworkMode string `json:"default_network_mode"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		ms.mu.Lock()
		if body.MasterID != "" {
			ms.cfg.MasterID = body.MasterID
		}
		if body.DefaultAgentPort > 0 && body.DefaultAgentPort <= 65535 {
			ms.cfg.DefaultAgentPort = body.DefaultAgentPort
		}
		if body.DefaultLocation != "" {
			ms.cfg.DefaultLocation = body.DefaultLocation
		}
		if body.DefaultNetworkMode == "lan_only" || body.DefaultNetworkMode == "auto" {
			ms.cfg.DefaultNetworkMode = body.DefaultNetworkMode
		}
		cfgCopy := ms.cfg
		ms.mu.Unlock()
		ms.saveConfig()
		writeJSON(w, 200, map[string]interface{}{"ok": true, "config": cfgCopy})
	})

	mux.HandleFunc("/api/both-privacy", func(w http.ResponseWriter, r *http.Request) {
		if ms.installRole != "both" {
			writeJSON(w, 403, map[string]interface{}{"ok": false, "error": "Student Self-Mode is only available when installed as Both (Master + Student)"})
			return
		}
		ms.mu.RLock()
		agentPort := ms.cfg.DefaultAgentPort
		ms.mu.RUnlock()
		if agentPort == 0 {
			agentPort = 12100
		}
		cl := &http.Client{Timeout: 3 * time.Second}
		base := fmt.Sprintf("http://127.0.0.1:%d", agentPort)
		if r.Method == "GET" {
			resp, err := cl.Get(base + "/health")
			if err != nil {
				writeJSON(w, 200, map[string]interface{}{"ok": false, "agent_online": false, "error": "Local Student Agent not running on port " + fmt.Sprint(agentPort)})
				return
			}
			defer resp.Body.Close()
			var health map[string]interface{}
			_ = json.NewDecoder(resp.Body).Decode(&health)
			health["agent_online"] = true
			health["ok"] = true
			writeJSON(w, 200, health)
			return
		}
		if r.Method == "POST" {
			_ = ensureLocalBothAgent(agentPort)
			bodyBytes, _ := io.ReadAll(io.LimitReader(r.Body, 16*1024))
			resp, err := cl.Post(base+"/privacy", "application/json", strings.NewReader(string(bodyBytes)))
			if err != nil {
				writeJSON(w, 502, map[string]interface{}{"ok": false, "error": err.Error()})
				return
			}
			defer resp.Body.Close()
			var out map[string]interface{}
			_ = json.NewDecoder(resp.Body).Decode(&out)
			writeJSON(w, resp.StatusCode, out)
			return
		}
		writeJSON(w, 405, map[string]string{"error": "GET or POST required"})
	})

	mux.HandleFunc("/api/both-start", func(w http.ResponseWriter, r *http.Request) {
		if ms.installRole != "both" {
			writeJSON(w, 403, map[string]interface{}{"ok": false, "error": "Only available in Both mode"})
			return
		}
		ms.mu.RLock()
		agentPort := ms.cfg.DefaultAgentPort
		ms.mu.RUnlock()
		if agentPort == 0 {
			agentPort = 12100
		}
		if err := ensureLocalBothAgent(agentPort); err != nil {
			writeJSON(w, 500, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "agent_online": true})
	})

	mux.HandleFunc("/api/both-import", func(w http.ResponseWriter, r *http.Request) {
		if ms.installRole != "both" {
			writeJSON(w, 403, map[string]interface{}{"ok": false, "error": "Only available in Both mode"})
			return
		}
		ms.mu.RLock()
		agentPort := ms.cfg.DefaultAgentPort
		ms.mu.RUnlock()
		if agentPort == 0 {
			agentPort = 12100
		}
		if err := ensureLocalBothAgent(agentPort); err != nil {
			writeJSON(w, 502, map[string]interface{}{"ok": false, "error": "Could not start Local Student Agent: " + err.Error()})
			return
		}
		bodyBytes, _ := io.ReadAll(io.LimitReader(r.Body, 2*1024*1024))
		cl := &http.Client{Timeout: 10 * time.Second}
		resp, err := cl.Post(fmt.Sprintf("http://127.0.0.1:%d/import", agentPort), "application/json", strings.NewReader(string(bodyBytes)))
		if err != nil {
			writeJSON(w, 502, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		defer resp.Body.Close()
		var out map[string]interface{}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		writeJSON(w, resp.StatusCode, out)
	})

	mux.HandleFunc("/api/computers/scan", func(w http.ResponseWriter, r *http.Request) {
		found := scanLANAgents()
		addedAny := false
		for _, item := range found {
			c := ComputerEntry{
				ID:       item["agent_id"].(string),
				Name:     item["hostname"].(string),
				Host:     item["host"].(string),
				Port:     item["port"].(int),
				MAC:      item["mac"].(string),
				Location: item["location"].(string),
			}
			if isNonLoopbackIP(c.Host) {
				ms.mu.Lock()
				replaced := false
				for i, existing := range ms.cfg.Computers {
					if existing.ID == c.ID || (existing.Host == c.Host && existing.Port == c.Port) {
						ms.cfg.Computers[i] = c
						replaced = true
						break
					}
				}
				if !replaced {
					ms.cfg.Computers = append(ms.cfg.Computers, c)
				}
				ms.mu.Unlock()
				addedAny = true
			}
			ms.connectLANComputer(c)
		}
		if addedAny {
			ms.saveConfig()
		}
		writeJSON(w, 200, map[string]interface{}{"discovered": found})
	})

	mux.HandleFunc("/api/computers", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			ms.mu.RLock()
			defer ms.mu.RUnlock()
			var list []protocol.AgentInfo
			for _, a := range ms.agents {
				list = append(list, *a)
			}
			writeJSON(w, 200, map[string]interface{}{
				"agents":    list,
				"directory": ms.cfg.Computers,
			})
		case "POST":
			var c ComputerEntry
			if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
				writeJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
			if c.ID == "" {
				c.ID = c.Host
			}
			if c.Port == 0 {
				c.Port = 12100
			}
			ms.mu.Lock()
			if isNonLoopbackIP(c.Host) {
				for existID, existInfo := range ms.agents {
					if existInfo != nil && (existInfo.LocalIP == c.Host || existInfo.TailscaleIP == c.Host) {
						c.ID = existID
						if c.Name == "" {
							c.Name = existInfo.Hostname
						}
						break
					}
				}
			}
			replaced := false
			for i, existing := range ms.cfg.Computers {
				if existing.ID == c.ID || (existing.Host == c.Host && existing.Port == c.Port) || (isNonLoopbackIP(c.Host) && existing.Host == c.Host) {
					ms.cfg.Computers[i] = c
					replaced = true
					break
				}
			}
			if !replaced {
				ms.cfg.Computers = append(ms.cfg.Computers, c)
			}
			ms.mu.Unlock()
			ms.saveConfig()
			ms.connectLANComputer(c)
			writeJSON(w, 200, c)
		case "DELETE":
			id := r.URL.Query().Get("id")
			ms.mu.Lock()
			delete(ms.lanWanted, id)
			if conn := ms.lanConns[id]; conn != nil {
				_ = conn.Close()
				delete(ms.lanConns, id)
			}
			delete(ms.agents, id)
			delete(ms.frames, id)
			delete(ms.agentSess, id)
			var kept []ComputerEntry
			for _, c := range ms.cfg.Computers {
				if c.ID != id {
					kept = append(kept, c)
				}
			}
			ms.cfg.Computers = kept
			ms.mu.Unlock()
			ms.saveConfig()
			writeJSON(w, 200, map[string]bool{"ok": true})
		}
	})

	mux.HandleFunc("/api/feature", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			AgentIDs   []string               `json:"agent_ids"`
			FeatureUID string                 `json:"feature_uid"`
			Action     string                 `json:"action"`
			Arguments  map[string]interface{} `json:"arguments"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if body.FeatureUID == protocol.FeaturePowerOn {
			mac, _ := body.Arguments["mac"].(string)
			if mac != "" {
				_ = sendWOL(mac)
			} else {
				for _, id := range body.AgentIDs {
					ms.mu.RLock()
					a := ms.agents[id]
					ms.mu.RUnlock()
					if a != nil && a.MAC != "" {
						_ = sendWOL(a.MAC)
					}
				}
			}
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}

		// Handle Demo broadcast state
		if body.FeatureUID == protocol.FeatureDemo || body.FeatureUID == protocol.FeatureShareOwnScreenFullScreen || body.FeatureUID == protocol.FeatureShareOwnScreenWindow {
			ms.demoMu.Lock()
			for _, id := range body.AgentIDs {
				if body.Action == "start" {
					ms.demoTargets[id] = true
				} else {
					delete(ms.demoTargets, id)
				}
			}
			ms.demoMu.Unlock()
			if body.Action == "start" {
				ms.startDemoLoop()
			}
		}

		cmd := protocol.FeatureCommand{
			FeatureUID: body.FeatureUID,
			Action:     body.Action,
			Arguments:  body.Arguments,
		}
		for _, id := range body.AgentIDs {
			_ = ms.sendToAgent(id, "feature", cmd)
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/ws/ui", func(w http.ResponseWriter, r *http.Request) {
		c, err := ws.Upgrade(w, r)
		if err != nil {
			return
		}
		ms.uiMu.Lock()
		ms.uiConns[c] = true
		ms.uiMu.Unlock()

		ms.mu.RLock()
		for _, a := range ms.agents {
			b, _ := protocol.MakeEnvelope("agent_update", "master", "", "", a)
			_ = c.WriteText(b)
		}
		for _, f := range ms.frames {
			b, _ := protocol.MakeEnvelope("frame", "master", "", "", f)
			_ = c.WriteText(b)
		}
		ms.mu.RUnlock()

		defer func() {
			ms.uiMu.Lock()
			delete(ms.uiConns, c)
			ms.uiMu.Unlock()
			_ = c.Close()
		}()

		for {
			_, msg, err := c.ReadMessage()
			if err != nil {
				return
			}
			var env protocol.Envelope
			if err := json.Unmarshal(msg, &env); err == nil && env.Type == "input" && env.To != "" {
				var ev protocol.InputEvent
				if err := json.Unmarshal(env.Payload, &ev); err == nil {
					_ = ms.sendToAgent(env.To, "input", ev)
				}
			}
		}
	})

	if *uiDir != "" {
		mux.HandleFunc("/configurator", func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, filepath.Join(*uiDir, "configurator.html"))
		})
		mux.Handle("/", http.FileServer(http.Dir(*uiDir)))
	} else {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<h1>AMURAN Monitor Master Backend Running</h1><p>Developed by BK</p>"))
		})
	}

	log.Printf("[amuran-master] listening on http://127.0.0.1%s (Developer: BK)", *listen)
	if err := http.ListenAndServe(*listen, mux); err != nil {
		log.Fatal(err)
	}
}
