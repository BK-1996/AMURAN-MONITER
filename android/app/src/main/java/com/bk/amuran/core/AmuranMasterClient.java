package com.bk.amuran.core;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.net.DatagramPacket;
import java.net.DatagramSocket;
import java.net.HttpURLConnection;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.InterfaceAddress;
import java.net.NetworkInterface;
import java.net.URL;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.security.KeyPair;
import java.security.PrivateKey;
import java.security.PublicKey;
import java.security.interfaces.ECPublicKey;
import java.util.ArrayList;
import java.util.Base64;
import java.util.Enumeration;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicLong;
import javax.crypto.spec.SecretKeySpec;

/**
 * AMURAN Monitor v3.1 Android View-Only Master Client.
 *
 * Strictly View-Only by architecture:
 *  - Role is always Master (never registers as a Student agent).
 *  - Supports FeatureRemoteView, FeatureScreenshot, and Master FeatureStopAgent.
 *  - Zero remote mouse/keyboard/lock/power/app/file control APIs exist or can be sent.
 */
public final class AmuranMasterClient {

    public static final String FEATURE_REMOTE_VIEW = "a18e545b-1321-4d4e-ac34-adc421c6e9c8";
    public static final String FEATURE_SCREENSHOT = "d5ee3aac-2a87-4d05-b827-0c20344490bd";
    public static final String FEATURE_STOP_AGENT = "c8e12a90-4a11-4f5c-b9e2-119988776601";
    public static final String FEATURE_APPROVE_PERMISSION = "c8e12a90-4a11-4f5c-b9e2-119988776603";
    public static final String FEATURE_UNPAIR_MASTER = "c8e12a90-4a11-4f5c-b9e2-119988776604";

    public interface Observer {
        void onRelayStatusChanged(boolean connected, String detail);
        void onAgentsChanged();
        void onAgentFrameUpdated(String agentId);
        void onError(String message);
    }

    public static final class PermissionRequestItem {
        public String requestId = "";
        public String agentId = "";
        public String hostname = "";
        public String username = "";
        public String action = "";
        public String reason = "";
        public String timestamp = "";
    }

    public interface PermissionListener {
        void onPermissionRequest(PermissionRequestItem request);
    }

    public static final class AgentState {
        public String id = "";
        public String hostname = "";
        public String username = "";
        public String os = "";
        public String localIp = "";
        public String tailscaleIp = "";
        public String location = "";
        public String connectionMode = "relay";
        public String keyName = "";
        public boolean online = false;
        public boolean e2eeActive = false;
        public boolean monitoringPaused = false;
        public String role = "";
        public String appVersion = "";
        public int screenWidth = 0;
        public int screenHeight = 0;
        public byte[] latestJpeg = null;
        public long lastFrameAt = 0L;
    }

    private static final class PendingAuth {
        KeyPair ecdhPair;
        byte[] challenge;
        String agentId;
        String agentEcdhPub;
    }

    private static final class E2EESession {
        String sessionId;
        SecretKeySpec aesKey;
        AtomicLong sendSeq = new AtomicLong(0);
        long establishedAt = System.currentTimeMillis();
    }

    private final String masterId;
    private final Observer observer;
    private final ExecutorService ioExec = Executors.newCachedThreadPool();
    private final ExecutorService featureExec = Executors.newSingleThreadExecutor();

    private AmuranCrypto.MasterBundle identity;
    private PrivateKey rsaPriv;

    private volatile String relayUrl = "";
    private volatile String customRoomId = "";
    private volatile String customRoomSecret = "";
    private volatile String activeWatchAgentId = "";
    private volatile String activeWatchQuality = "auto";
    private volatile PermissionListener permissionListener;
    private volatile boolean running = false;
    private volatile boolean relayConnected = false;

    private SimpleWsClient relayConn;
    private final Map<String, SimpleWsClient> lanConns = new ConcurrentHashMap<>();
    private final Map<String, SimpleWsClient> connsByAgent = new ConcurrentHashMap<>();
    private final Map<String, Integer> directHosts = new ConcurrentHashMap<>();
    private final Map<String, AgentState> agents = new ConcurrentHashMap<>();
    private final Map<String, PendingAuth> pendingByChallenge = new ConcurrentHashMap<>();
    private final Map<String, E2EESession> sessionsByAgent = new ConcurrentHashMap<>();
    private final Map<String, Long> lastAuthAttemptAt = new ConcurrentHashMap<>();
    private final Map<String, Boolean> dismissedIds = new ConcurrentHashMap<>();
    private final Map<String, Boolean> dismissedIps = new ConcurrentHashMap<>();
    private final Map<String, Long> seenPermissionIds = new ConcurrentHashMap<>();
    private volatile boolean directLoopRunning = false;

    public static boolean isNonLoopbackIp(String ip) {
        if (ip == null) return false;
        String s = ip.trim();
        return !s.isEmpty() && !"127.0.0.1".equals(s) && !"::1".equals(s) && !"0.0.0.0".equals(s);
    }

    public AgentState findAgentByIp(String ip) {
        if (!isNonLoopbackIp(ip)) return null;
        String target = ip.trim();
        for (AgentState st : agents.values()) {
            if (target.equals(st.localIp) || target.equals(st.tailscaleIp)) return st;
        }
        return null;
    }

    public AmuranMasterClient(String masterId, Observer observer) {
        this.masterId = (masterId != null && !masterId.isEmpty())
                ? masterId
                : ("android-master-" + Long.toHexString(System.currentTimeMillis() & 0xFFFFFL));
        this.observer = observer;
    }

    public synchronized void setIdentity(AmuranCrypto.MasterBundle bundle) throws Exception {
        this.identity = bundle;
        this.rsaPriv = AmuranCrypto.parsePrivateKeyPem(bundle.privateKeyPem);
        if (bundle.publicKeyPem == null || bundle.publicKeyPem.isEmpty()) {
            PublicKey pub = AmuranCrypto.derivePublicFromPrivate(this.rsaPriv);
            bundle.publicKeyPem = AmuranCrypto.encodePublicKeyPem(pub);
        }
        if (bundle.fingerprint == null || bundle.fingerprint.isEmpty()) {
            PublicKey pub = AmuranCrypto.parsePublicKeyPem(bundle.publicKeyPem);
            bundle.fingerprint = AmuranCrypto.publicKeyFingerprint(pub);
        }
        if (bundle.roomId == null || bundle.roomId.isEmpty()) {
            bundle.roomId = bundle.fingerprint;
        }
        if ((relayUrl == null || relayUrl.isEmpty()) && bundle.relayUrl != null && !bundle.relayUrl.isEmpty()) {
            relayUrl = bundle.relayUrl;
        }
    }

    public AmuranCrypto.MasterBundle getIdentity() {
        return identity;
    }

    public String getMasterId() {
        return masterId;
    }

    public String getEffectiveRoomId() {
        if (customRoomId != null && !customRoomId.isEmpty()) return customRoomId;
        return identity != null ? identity.roomId : "";
    }

    public String getEffectiveRoomSecret() {
        if (customRoomSecret != null && !customRoomSecret.isEmpty()) return customRoomSecret;
        return identity != null ? identity.roomSecret : "";
    }

    public String getRelayUrl() {
        return relayUrl;
    }

    public boolean isRelayConnected() {
        return relayConnected;
    }

    public void configureTransport(String newRelayUrl, String roomId, String roomSecret) {
        this.relayUrl = newRelayUrl != null ? newRelayUrl.trim() : "";
        this.customRoomId = roomId != null ? roomId.trim() : "";
        this.customRoomSecret = roomSecret != null ? roomSecret.trim() : "";
        reconnectRelay();
    }

    public void startRelayLoop() {
        if (running) {
            reconnectRelay();
            return;
        }
        running = true;
        Thread t = new Thread(() -> {
            while (running) {
                String rUrl = relayUrl;
                String room = getEffectiveRoomId();
                if (rUrl == null || rUrl.isEmpty() || room.isEmpty() || rsaPriv == null) {
                    try { Thread.sleep(1000); } catch (InterruptedException ignored) { break; }
                    continue;
                }
                try {
                    String base = rUrl.endsWith("/") ? rUrl.substring(0, rUrl.length() - 1) : rUrl;
                    StringBuilder wsUrl = new StringBuilder(base)
                            .append("/ws/master?room=").append(URLEncoder.encode(room, "UTF-8"))
                            .append("&id=").append(URLEncoder.encode(masterId, "UTF-8"));
                    String sec = getEffectiveRoomSecret();
                    if (!sec.isEmpty()) {
                        String admit = AmuranCrypto.computeRoomAdmitTag(sec, room);
                        wsUrl.append("&admit=").append(URLEncoder.encode(admit, "UTF-8"));
                    }

                    final Object lock = new Object();
                    SimpleWsClient client = new SimpleWsClient(wsUrl.toString(), new SimpleWsClient.Listener() {
                        @Override
                        public void onOpen(SimpleWsClient c) {
                            relayConn = c;
                            relayConnected = true;
                            if (observer != null) observer.onRelayStatusChanged(true, rUrl);
                        }

                        @Override
                        public void onMessage(SimpleWsClient c, String text) {
                            handleIncomingEnvelope(c, text, "relay");
                        }

                        @Override
                        public void onClose(SimpleWsClient c, String reason) {
                            if (relayConn == c) relayConn = null;
                            relayConnected = false;
                            for (Map.Entry<String, SimpleWsClient> e : new ArrayList<>(connsByAgent.entrySet())) {
                                if (e.getValue() == c) {
                                    connsByAgent.remove(e.getKey(), c);
                                    sessionsByAgent.remove(e.getKey());
                                    AgentState st = agents.get(e.getKey());
                                    if (st != null && "relay".equals(st.connectionMode)) {
                                        st.online = false;
                                        st.e2eeActive = false;
                                    }
                                }
                            }
                            if (observer != null) observer.onRelayStatusChanged(false, reason);
                            synchronized (lock) { lock.notifyAll(); }
                        }
                    });
                    client.connect(5000);
                    synchronized (lock) {
                        while (running && client.isOpen() && rUrl.equals(relayUrl) && room.equals(getEffectiveRoomId())) {
                            lock.wait(1000);
                        }
                    }
                    client.close("reconnect");
                } catch (Exception ex) {
                    relayConnected = false;
                    if (observer != null) {
                        observer.onRelayStatusChanged(false, ex.getMessage() != null ? ex.getMessage() : "Relay offline");
                    }
                }
                if (running) {
                    try { Thread.sleep(400); } catch (InterruptedException ignored) { break; }
                }
            }
        }, "AmuranRelayLoop");
        t.setDaemon(true);
        t.start();
    }

    public void reconnectRelay() {
        SimpleWsClient c = relayConn;
        if (c != null) {
            ioExec.execute(() -> c.close("reconfigure"));
        }
    }

    /**
     * Called when the Android device changes network (e.g. Wi-Fi <-> Mobile Data).
     * Verifies open LAN sockets, cleanly falls back to Cross-ISP Relay, and resumes live watching.
     */
    public void onNetworkChanged() {
        ioExec.execute(() -> {
            lastAuthAttemptAt.clear();
            for (Map.Entry<String, SimpleWsClient> e : new ArrayList<>(lanConns.entrySet())) {
                SimpleWsClient c = e.getValue();
                if (c != null && !c.tryPingNow()) {
                    lanConns.remove(e.getKey(), c);
                    sessionsByAgent.remove(e.getKey());
                }
            }
            SimpleWsClient rc = relayConn;
            if (rc != null) {
                rc.close("network_changed");
            }
            if (!relayUrl.isEmpty() && identity != null) {
                startRelayLoop();
            }
        });
    }

    public List<Map<String, Object>> scanLanAgentsSync() {
        dismissedIds.clear();
        dismissedIps.clear();
        List<Map<String, Object>> found = new ArrayList<>();
        Map<String, Boolean> seen = new ConcurrentHashMap<>();
        List<String> subnetBases = new ArrayList<>();
        List<String> selfIps = new ArrayList<>();
        try (DatagramSocket sock = new DatagramSocket()) {
            sock.setBroadcast(true);
            sock.setSoTimeout(1300);
            byte[] probe = "AMURAN_DISCOVER".getBytes(StandardCharsets.US_ASCII);
            try {
                sock.send(new DatagramPacket(probe, probe.length, InetAddress.getByName("255.255.255.255"), 12101));
            } catch (Exception ignored) {}

            try {
                Enumeration<NetworkInterface> ifaces = NetworkInterface.getNetworkInterfaces();
                while (ifaces != null && ifaces.hasMoreElements()) {
                    NetworkInterface iface = ifaces.nextElement();
                    if (!iface.isUp() || iface.isLoopback()) continue;
                    for (InterfaceAddress ia : iface.getInterfaceAddresses()) {
                        InetAddress addr = ia.getAddress();
                        if (addr instanceof Inet4Address) {
                            byte[] rawIp = addr.getAddress();
                            String ipStr = addr.getHostAddress();
                            selfIps.add(ipStr);
                            if (!((rawIp[0] & 0xFF) == 100 && (rawIp[1] & 0xFF) >= 64 && (rawIp[1] & 0xFF) <= 127)) {
                                String base = (rawIp[0] & 0xFF) + "." + (rawIp[1] & 0xFF) + "." + (rawIp[2] & 0xFF) + ".";
                                if (!subnetBases.contains(base)) subnetBases.add(base);
                            }
                        }
                        InetAddress bcast = ia.getBroadcast();
                        if (bcast != null) {
                            try {
                                sock.send(new DatagramPacket(probe, probe.length, bcast, 12101));
                            } catch (Exception ignored) {}
                        }
                    }
                }
            } catch (Exception ignored) {}

            // Parallel /24 unicast sweep (UDP :12101 + HTTP :12100/health fallback) for Wi-Fi routers that drop broadcasts
            if (!subnetBases.isEmpty()) {
                ExecutorService probePool = Executors.newFixedThreadPool(32);
                CountDownLatch sweepLatch = new CountDownLatch(subnetBases.size() * 254);
                for (String base : subnetBases) {
                    for (int host = 1; host <= 254; host++) {
                        final String targetIp = base + host;
                        probePool.execute(() -> {
                            try {
                                if (selfIps.contains(targetIp)) return;
                                try {
                                    sock.send(new DatagramPacket(probe, probe.length, InetAddress.getByName(targetIp), 12101));
                                } catch (Exception ignored) {}
                                try {
                                    URL u = new URL("http://" + targetIp + ":12100/health");
                                    HttpURLConnection hc = (HttpURLConnection) u.openConnection();
                                    hc.setConnectTimeout(360);
                                    hc.setReadTimeout(360);
                                    if (hc.getResponseCode() == 200) {
                                        String json = readSmallStream(hc.getInputStream());
                                        Map<String, Object> info = MiniJson.parseObject(json);
                                        String aid = MiniJson.str(info, "id");
                                        if (!aid.isEmpty() && seen.putIfAbsent(aid, Boolean.TRUE) == null) {
                                            info.put("agent_id", aid);
                                            info.put("host", targetIp);
                                            info.put("port", 12100);
                                            synchronized (found) { found.add(info); }
                                            connectLanAgent(aid, targetIp, 12100);
                                        }
                                    }
                                    hc.disconnect();
                                } catch (Exception ignored) {}
                            } finally {
                                sweepLatch.countDown();
                            }
                        });
                    }
                }
                try { sweepLatch.await(1600, TimeUnit.MILLISECONDS); } catch (InterruptedException ignored) {}
                probePool.shutdownNow();
            }

            byte[] buf = new byte[2048];
            long deadline = System.currentTimeMillis() + 900;
            while (System.currentTimeMillis() < deadline) {
                try {
                    DatagramPacket pkt = new DatagramPacket(buf, buf.length);
                    sock.receive(pkt);
                    String raw = new String(pkt.getData(), pkt.getOffset(), pkt.getLength(), StandardCharsets.UTF_8);
                    Map<String, Object> beacon = MiniJson.parseObject(raw);
                    String aid = MiniJson.str(beacon, "agent_id");
                    if (!aid.isEmpty() && seen.putIfAbsent(aid, Boolean.TRUE) == null) {
                        beacon.put("host", pkt.getAddress().getHostAddress());
                        synchronized (found) { found.add(beacon); }
                        int port = MiniJson.numInt(beacon, "port", 12100);
                        connectLanAgent(aid, pkt.getAddress().getHostAddress(), port);
                    }
                } catch (Exception timeoutOrBad) {
                    break;
                }
            }
        } catch (Exception ex) {
            if (observer != null) observer.onError("LAN scan error: " + ex.getMessage());
        }
        return found;
    }

    private static String readSmallStream(InputStream is) throws Exception {
        ByteArrayOutputStream baos = new ByteArrayOutputStream();
        byte[] buf = new byte[4096];
        int n;
        while ((n = is.read(buf)) >= 0) baos.write(buf, 0, n);
        return new String(baos.toByteArray(), StandardCharsets.UTF_8);
    }

    public void startDirectReconnectLoop() {
        if (directLoopRunning) return;
        directLoopRunning = true;
        Thread t = new Thread(() -> {
            while (directLoopRunning) {
                try {
                    Thread.sleep(3000);
                } catch (InterruptedException ignored) {
                    break;
                }
                if (rsaPriv == null) continue;
                for (Map.Entry<String, Integer> entry : new ArrayList<>(directHosts.entrySet())) {
                    String h = entry.getKey();
                    int p = entry.getValue() != null ? entry.getValue() : 12100;
                    if (!isNonLoopbackIp(h) || dismissedIps.containsKey(h)) continue;
                    SimpleWsClient byHost = lanConns.get(h + ":" + p);
                    if (byHost != null && byHost.isOpen()) continue;
                    AgentState st = findAgentByIp(h);
                    if (st != null && st.online && st.e2eeActive) {
                        SimpleWsClient cur = connsByAgent.get(st.id);
                        if (cur != null && cur.isOpen()) continue;
                    }
                    connectLanAgent("", h, p);
                }
            }
        }, "AmuranDirectReconnect");
        t.setDaemon(true);
        t.start();
    }

    public void connectLanAgent(String agentIdHint, String host, int port) {
        if (host == null || host.trim().isEmpty()) return;
        String cleanHost = host.trim();
        dismissedIps.remove(cleanHost);
        if (agentIdHint != null && !agentIdHint.isEmpty()) dismissedIds.remove(agentIdHint);
        int p = port > 0 ? port : 12100;
        if (isNonLoopbackIp(cleanHost)) {
            directHosts.put(cleanHost, p);
            startDirectReconnectLoop();
        }

        // If already connected to a Student PC with the same non-loopback IP, ignore duplicate dial and reuse existing PC
        if (isNonLoopbackIp(cleanHost)) {
            AgentState existingByIp = findAgentByIp(cleanHost);
            if (existingByIp != null && existingByIp.online) {
                SimpleWsClient cByAct = connsByAgent.get(existingByIp.id);
                SimpleWsClient cById = lanConns.get(existingByIp.id);
                SimpleWsClient cByHost = lanConns.get(cleanHost + ":" + p);
                if ((cByAct != null && cByAct.isOpen()) || (cById != null && cById.isOpen()) || (cByHost != null && cByHost.isOpen())) {
                    return;
                }
            }
        }

        String key = (agentIdHint != null && !agentIdHint.isEmpty()) ? agentIdHint : (cleanHost + ":" + p);
        SimpleWsClient existing = lanConns.get(key);
        if (existing != null && existing.isOpen()) return;

        ioExec.execute(() -> {
            try {
                String url = "ws://" + cleanHost + ":" + p + "/ws";
                SimpleWsClient c = new SimpleWsClient(url, new SimpleWsClient.Listener() {
                    @Override
                    public void onOpen(SimpleWsClient client) {
                        lanConns.put(key, client);
                        try {
                            String aidTarget = agentIdHint != null ? agentIdHint : "";
                            if (!aidTarget.isEmpty() && !sessionsByAgent.containsKey(aidTarget)) {
                                lastAuthAttemptAt.put(aidTarget, System.currentTimeMillis());
                                sendEnvelope(client, "auth_request", aidTarget, "", null);
                            }
                        } catch (Exception ignored) {}
                    }

                    @Override
                    public void onMessage(SimpleWsClient client, String text) {
                        handleIncomingEnvelope(client, text, "lan");
                    }

                    @Override
                    public void onClose(SimpleWsClient client, String reason) {
                        lanConns.remove(key, client);
                        for (Map.Entry<String, SimpleWsClient> ce : new ArrayList<>(lanConns.entrySet())) {
                            if (ce.getValue() == client) {
                                lanConns.remove(ce.getKey(), client);
                            }
                        }
                        List<String> affected = new ArrayList<>();
                        if (agentIdHint != null && !agentIdHint.isEmpty()) affected.add(agentIdHint);
                        for (Map.Entry<String, SimpleWsClient> ae : new ArrayList<>(connsByAgent.entrySet())) {
                            if (ae.getValue() == client) {
                                if (!affected.contains(ae.getKey())) affected.add(ae.getKey());
                                connsByAgent.remove(ae.getKey(), client);
                            }
                        }
                        for (String aid : affected) {
                            sessionsByAgent.remove(aid);
                            lastAuthAttemptAt.remove(aid);
                            AgentState st = agents.get(aid);
                            if (st != null) {
                                SimpleWsClient rc = relayConn;
                                if (rc != null && rc.isOpen() && rsaPriv != null) {
                                    st.connectionMode = "relay";
                                    st.e2eeActive = false;
                                    try {
                                        sendEnvelope(rc, "auth_request", aid, getEffectiveRoomId(), null);
                                    } catch (Exception ignored) {}
                                } else {
                                    st.online = false;
                                    st.e2eeActive = false;
                                }
                            }
                        }
                        if (!affected.isEmpty() && observer != null) observer.onAgentsChanged();
                    }
                });
                c.connect(3500);
            } catch (Exception ex) {
                if (observer != null) observer.onError("LAN connect failed (" + host + ":" + p + "): " + ex.getMessage());
            }
        });
    }

    public List<AgentState> getAgentsSnapshot() {
        return new ArrayList<>(agents.values());
    }

    public AgentState getAgent(String agentId) {
        return agentId != null ? agents.get(agentId) : null;
    }

    public void setPermissionListener(PermissionListener listener) {
        this.permissionListener = listener;
    }

    public String getActiveWatchQuality() {
        return activeWatchQuality;
    }

    public void setActiveWatchQuality(String qualityMode) {
        String q = qualityMode == null ? "auto" : qualityMode.trim().toLowerCase();
        if (!"high".equals(q) && !"medium".equals(q) && !"low".equals(q)) {
            q = "auto";
        }
        this.activeWatchQuality = q;
    }

    /**
     * Requests or stops live view-only screen stream for the given agent (FeatureRemoteView).
     */
    public void requestRemoteView(String agentId, boolean start) {
        requestRemoteView(agentId, start, activeWatchQuality);
    }

    public void requestRemoteView(String agentId, boolean start, String qualityMode) {
        if (qualityMode != null && !qualityMode.trim().isEmpty()) {
            setActiveWatchQuality(qualityMode);
        }
        if (start && agentId != null && !agentId.isEmpty()) {
            activeWatchAgentId = agentId;
        } else if (!start && agentId != null && agentId.equals(activeWatchAgentId)) {
            activeWatchAgentId = "";
        }
        Map<String, Object> args = null;
        if (start) {
            args = new LinkedHashMap<>();
            args.put("quality_mode", activeWatchQuality);
        }
        sendViewOnlyFeature(agentId, FEATURE_REMOTE_VIEW, start ? "start" : "stop", args);
    }

    /**
     * Responds to a Student Master-Permission Request (e.g. UNINSTALL approval/denial).
     */
    public void respondPermission(String agentId, String requestId, boolean approved, String reason) {
        if (agentId == null || agentId.isEmpty() || requestId == null || requestId.isEmpty()) return;
        Map<String, Object> args = new LinkedHashMap<>();
        args.put("request_id", requestId);
        args.put("approved", approved);
        args.put("reason", reason != null ? reason : (approved ? "Approved by Android Master" : "Denied by Android Master"));
        sendViewOnlyFeature(agentId, FEATURE_APPROVE_PERMISSION, "start", args);
    }

    /**
     * Requests a single fresh encrypted screenshot frame from the given agent (FeatureScreenshot).
     */
    public void requestScreenshot(String agentId) {
        sendViewOnlyFeature(agentId, FEATURE_SCREENSHOT, "trigger");
    }

    /**
     * Stops Student monitoring cleanly on the selected endpoint (FeatureStopAgent).
     */
    public void stopStudentAgent(String agentId) {
        sendViewOnlyFeature(agentId, FEATURE_STOP_AGENT, "start");
    }

    /**
     * Removes a Student PC from the Master list (and optionally unpairs this Master from that Student PC).
     */
    public void removeStudent(String agentId, boolean unpairRemote) {
        if (agentId == null || agentId.isEmpty()) return;
        AgentState removed = agents.get(agentId);
        if (unpairRemote && sessionsByAgent.containsKey(agentId)) {
            sendViewOnlyFeatureNow(agentId, FEATURE_UNPAIR_MASTER, "start");
        }
        dismissedIds.put(agentId, Boolean.TRUE);
        if (removed != null) {
            if (isNonLoopbackIp(removed.localIp)) {
                dismissedIps.put(removed.localIp, Boolean.TRUE);
                directHosts.remove(removed.localIp);
            }
            if (isNonLoopbackIp(removed.tailscaleIp)) {
                dismissedIps.put(removed.tailscaleIp, Boolean.TRUE);
                directHosts.remove(removed.tailscaleIp);
            }
        }
        agents.remove(agentId);
        sessionsByAgent.remove(agentId);
        connsByAgent.remove(agentId);
        lastAuthAttemptAt.remove(agentId);
        SimpleWsClient byId = lanConns.remove(agentId);
        if (byId != null) ioExec.execute(() -> byId.close("removed"));
        if (removed != null && !removed.localIp.isEmpty()) {
            SimpleWsClient byHost = lanConns.remove(removed.localIp + ":12100");
            if (byHost != null && byHost != byId) ioExec.execute(() -> byHost.close("removed"));
        }
        if (removed != null && !removed.tailscaleIp.isEmpty()) {
            SimpleWsClient byTs = lanConns.remove(removed.tailscaleIp + ":12100");
            if (byTs != null && byTs != byId) ioExec.execute(() -> byTs.close("removed"));
        }
        if (observer != null) observer.onAgentsChanged();
    }

    public static boolean isLegacyVersionBelow21(String ver) {
        if (ver == null || ver.trim().isEmpty()) return true;
        try {
            String clean = ver.trim().replaceFirst("^[vV]", "").split("-")[0];
            String[] parts = clean.split("\\.");
            int maj = parts.length > 0 ? Integer.parseInt(parts[0]) : 0;
            int min = parts.length > 1 ? Integer.parseInt(parts[1]) : 0;
            return (maj < 2) || (maj == 2 && min < 1);
        } catch (Exception ignored) {
            return false;
        }
    }

    private void sendViewOnlyFeature(String agentId, String featureUid, String action) {
        sendViewOnlyFeature(agentId, featureUid, action, null);
    }

    private void sendViewOnlyFeature(String agentId, String featureUid, String action, Map<String, Object> arguments) {
        if (!FEATURE_REMOTE_VIEW.equals(featureUid)
                && !FEATURE_SCREENSHOT.equals(featureUid)
                && !FEATURE_STOP_AGENT.equals(featureUid)
                && !FEATURE_APPROVE_PERMISSION.equals(featureUid)
                && !FEATURE_UNPAIR_MASTER.equals(featureUid)) {
            return; // Enforce View-Only + Stop/Approve/Unpair Agent contract (zero remote control)
        }
        featureExec.execute(() -> sendViewOnlyFeatureNow(agentId, featureUid, action, arguments));
    }

    private void sendViewOnlyFeatureNow(String agentId, String featureUid, String action) {
        sendViewOnlyFeatureNow(agentId, featureUid, action, null);
    }

    private void sendViewOnlyFeatureNow(String agentId, String featureUid, String action, Map<String, Object> arguments) {
        try {
            E2EESession sess = sessionsByAgent.get(agentId);
            if (sess == null || sess.aesKey == null) return;
            Map<String, Object> cmd = new LinkedHashMap<>();
            cmd.put("feature_uid", featureUid);
            cmd.put("action", action);
            if (arguments != null && !arguments.isEmpty()) {
                cmd.put("arguments", arguments);
            }
            long seq = sess.sendSeq.incrementAndGet();
            String ct = AmuranCrypto.sealMessage(sess.aesKey, AmuranCrypto.DIR_MASTER_TO_AGENT, seq,
                    MiniJson.stringify(cmd).getBytes(StandardCharsets.UTF_8));

            Map<String, Object> pkt = new LinkedHashMap<>();
            pkt.put("session_id", sess.sessionId);
            pkt.put("seq", seq);
            pkt.put("inner_type", "feature");
            pkt.put("ciphertext_b64", ct);

            SimpleWsClient c = pickConnForAgent(agentId);
            if (c != null && c.isOpen()) {
                sendEnvelope(c, "encrypted", agentId, getEffectiveRoomId(), pkt);
            }
        } catch (Exception ignored) {}
    }

    public void shutdown() {
        running = false;
        directLoopRunning = false;
        SimpleWsClient rc = relayConn;
        if (rc != null) rc.close("shutdown");
        for (SimpleWsClient c : lanConns.values()) c.close("shutdown");
        lanConns.clear();
        connsByAgent.clear();
        featureExec.shutdownNow();
        ioExec.shutdownNow();
    }

    private SimpleWsClient pickConnForAgent(String agentId) {
        SimpleWsClient direct = connsByAgent.get(agentId);
        if (direct != null && direct.isOpen()) return direct;
        SimpleWsClient lan = lanConns.get(agentId);
        if (lan != null && lan.isOpen()) return lan;
        AgentState st = agents.get(agentId);
        if (st != null) {
            if (!st.localIp.isEmpty()) {
                SimpleWsClient byHost = lanConns.get(st.localIp + ":12100");
                if (byHost != null && byHost.isOpen()) return byHost;
            }
            if (!st.tailscaleIp.isEmpty()) {
                SimpleWsClient byTs = lanConns.get(st.tailscaleIp + ":12100");
                if (byTs != null && byTs.isOpen()) return byTs;
            }
        }
        SimpleWsClient rc = relayConn;
        if (rc != null && rc.isOpen()) return rc;
        return null;
    }

    private void handleIncomingEnvelope(SimpleWsClient conn, String rawJson, String mode) {
        try {
            Map<String, Object> env = MiniJson.parseObject(rawJson);
            String type = MiniJson.str(env, "type");
            String from = MiniJson.str(env, "from");
            Map<String, Object> payload = MiniJson.obj(env, "payload");

            switch (type) {
                case "register":
                case "heartbeat": {
                    if (payload == null) return;
                    String aid = MiniJson.str(payload, "id");
                    if (aid.isEmpty()) aid = from;
                    if (aid.isEmpty()) return;
                    String newLocalIp = MiniJson.str(payload, "local_ip");
                    String newTsIp = MiniJson.str(payload, "tailscale_ip");
                    if (dismissedIds.containsKey(aid)
                            || (isNonLoopbackIp(newLocalIp) && dismissedIps.containsKey(newLocalIp))
                            || (isNonLoopbackIp(newTsIp) && dismissedIps.containsKey(newTsIp))) {
                        return;
                    }

                    // Deduplicate same non-loopback IP so reconnecting/restarted PC does not spawn a second card
                    byte[] carriedJpeg = null;
                    for (Map.Entry<String, AgentState> entry : new ArrayList<>(agents.entrySet())) {
                        String oldId = entry.getKey();
                        AgentState oldSt = entry.getValue();
                        if (!aid.equals(oldId) && oldSt != null && ((isNonLoopbackIp(newLocalIp) && newLocalIp.equals(oldSt.localIp))
                                || (isNonLoopbackIp(newTsIp) && newTsIp.equals(oldSt.tailscaleIp)))) {
                            if (oldSt.latestJpeg != null && oldSt.latestJpeg.length > 0) {
                                carriedJpeg = oldSt.latestJpeg;
                            }
                            agents.remove(oldId);
                            SimpleWsClient dupConn = lanConns.remove(oldId);
                            if (dupConn != null && dupConn != conn) {
                                ioExec.execute(() -> dupConn.close("dedup_ip"));
                            }
                        }
                    }

                    AgentState st = agents.computeIfAbsent(aid, k -> new AgentState());
                    if (st.latestJpeg == null && carriedJpeg != null) {
                        st.latestJpeg = carriedJpeg;
                    }
                    st.id = aid;
                    st.hostname = MiniJson.str(payload, "hostname");
                    st.username = MiniJson.str(payload, "username");
                    st.os = MiniJson.str(payload, "os");
                    st.localIp = newLocalIp;
                    st.tailscaleIp = newTsIp;
                    st.location = MiniJson.str(payload, "location");
                    st.connectionMode = !MiniJson.str(payload, "connection_mode").isEmpty()
                            ? MiniJson.str(payload, "connection_mode") : mode;
                    st.keyName = MiniJson.str(payload, "key_name");
                    st.appVersion = MiniJson.str(payload, "app_version");
                    st.online = MiniJson.bool(payload, "online", true);
                    st.e2eeActive = sessionsByAgent.containsKey(aid);
                    st.monitoringPaused = MiniJson.bool(payload, "monitoring_paused", false);
                    if (st.monitoringPaused) {
                        st.latestJpeg = null;
                    }
                    st.screenWidth = MiniJson.numInt(payload, "screen_width", st.screenWidth);
                    st.screenHeight = MiniJson.numInt(payload, "screen_height", st.screenHeight);
                    if ("lan".equals(mode)) lanConns.put(aid, conn);
                    SimpleWsClient curConn = connsByAgent.get(aid);
                    boolean curOpen = (curConn != null && curConn.isOpen());
                    boolean isFreshRegister = "register".equals(type);
                    boolean switchedConn = (conn != curConn) && ("lan".equals(mode) || !curOpen || isFreshRegister);
                    if (switchedConn) {
                        connsByAgent.put(aid, conn);
                        if (curConn != null) {
                            sessionsByAgent.remove(aid);
                            lastAuthAttemptAt.remove(aid);
                        }
                    } else if (!curOpen) {
                        connsByAgent.put(aid, conn);
                    }
                    if (observer != null) observer.onAgentsChanged();

                    E2EESession sess = sessionsByAgent.get(aid);
                    if (sess == null && rsaPriv != null) {
                        long now = System.currentTimeMillis();
                        Long lastTry = lastAuthAttemptAt.get(aid);
                        if (switchedConn || lastTry == null || (now - lastTry) > 3500) {
                            lastAuthAttemptAt.put(aid, now);
                            SimpleWsClient authConn = connsByAgent.get(aid);
                            if (authConn == null || !authConn.isOpen()) authConn = conn;
                            sendEnvelope(authConn, "auth_request", aid, getEffectiveRoomId(), null);
                        }
                    }
                    break;
                }
                case "agent_offline": {
                    String aid = payload != null ? MiniJson.str(payload, "id") : from;
                    AgentState st = agents.get(aid);
                    if (st != null) {
                        st.online = false;
                        st.e2eeActive = false;
                    }
                    sessionsByAgent.remove(aid);
                    if (observer != null) observer.onAgentsChanged();
                    break;
                }
                case "auth_challenge": {
                    if (payload == null || rsaPriv == null || identity == null) return;
                    E2EESession existingSess = sessionsByAgent.get(from);
                    if (existingSess != null && connsByAgent.get(from) == conn && conn != null && conn.isOpen()
                            && (System.currentTimeMillis() - existingSess.establishedAt) < 1500) {
                        return;
                    }
                    String cid = MiniJson.str(payload, "challenge_id");
                    String chB64 = MiniJson.str(payload, "challenge");
                    String agentEcdh = MiniJson.str(payload, "agent_ecdh_pub");
                    byte[] chBytes = Base64.getDecoder().decode(chB64);

                    KeyPair kp = AmuranCrypto.generateECDHKey();
                    String masterEcdh = AmuranCrypto.ecdhPublic65BBase64((ECPublicKey) kp.getPublic());
                    byte[] transcript = AmuranCrypto.buildAuthTranscript(chBytes, agentEcdh, masterEcdh, masterId);
                    String signature = AmuranCrypto.signChallenge(rsaPriv, transcript);

                    PendingAuth pa = new PendingAuth();
                    pa.ecdhPair = kp;
                    pa.challenge = chBytes;
                    pa.agentId = from;
                    pa.agentEcdhPub = agentEcdh;
                    pendingByChallenge.put(cid, pa);

                    Map<String, Object> resp = new LinkedHashMap<>();
                    resp.put("challenge_id", cid);
                    resp.put("key_name", identity.keyName);
                    resp.put("fingerprint", identity.fingerprint);
                    resp.put("master_ecdh_pub", masterEcdh);
                    resp.put("signature", signature);
                    sendEnvelope(conn, "auth_response", from, getEffectiveRoomId(), resp);
                    break;
                }
                case "auth_result": {
                    if (payload == null) return;
                    String cid = MiniJson.str(payload, "challenge_id");
                    boolean ok = MiniJson.bool(payload, "ok", false);
                    PendingAuth pa = pendingByChallenge.remove(cid);
                    if (!ok || pa == null) {
                        if (!ok && observer != null) {
                            observer.onError("Auth rejected by " + from + ": " + MiniJson.str(payload, "message"));
                        }
                        return;
                    }
                    E2EESession sess = new E2EESession();
                    sess.sessionId = MiniJson.str(payload, "session_id");
                    sess.aesKey = AmuranCrypto.deriveAesGcmKey(pa.ecdhPair.getPrivate(), pa.agentEcdhPub, pa.challenge);
                    sess.establishedAt = System.currentTimeMillis();
                    sessionsByAgent.put(from, sess);
                    if (conn != null && conn.isOpen()) {
                        connsByAgent.put(from, conn);
                        if ("lan".equals(mode)) lanConns.put(from, conn);
                    }
                    AgentState st = agents.computeIfAbsent(from, k -> new AgentState());
                    st.id = from;
                    st.e2eeActive = true;
                    st.online = true;
                    st.role = MiniJson.str(payload, "role");
                    if (from.equals(activeWatchAgentId)) {
                        Map<String, Object> args = new LinkedHashMap<>();
                        args.put("quality_mode", activeWatchQuality);
                        sendViewOnlyFeatureNow(from, FEATURE_REMOTE_VIEW, "start", args);
                    }
                    if (observer != null) observer.onAgentsChanged();
                    break;
                }
                case "encrypted": {
                    if (payload == null) return;
                    E2EESession sess = sessionsByAgent.get(from);
                    if (sess == null || sess.aesKey == null) return;
                    String pktSid = MiniJson.str(payload, "session_id");
                    if (!pktSid.isEmpty() && !pktSid.equals(sess.sessionId)) {
                        return;
                    }
                    String innerType = MiniJson.str(payload, "inner_type");
                    long seq = MiniJson.numLong(payload, "seq", 0);
                    String ctB64 = MiniJson.str(payload, "ciphertext_b64");
                    byte[] plain;
                    try {
                        plain = AmuranCrypto.openMessage(sess.aesKey, AmuranCrypto.DIR_AGENT_TO_MASTER, seq, ctB64);
                    } catch (Exception decErr) {
                        sessionsByAgent.remove(from, sess);
                        if (rsaPriv != null && conn != null && conn.isOpen()) {
                            sendEnvelope(conn, "auth_request", from, getEffectiveRoomId(), null);
                        }
                        return;
                    }
                    if ("frame".equals(innerType) || "screenshot".equals(innerType)) {
                        AgentState st = agents.computeIfAbsent(from, k -> new AgentState());
                        if (st.monitoringPaused) break;
                        Map<String, Object> frame = MiniJson.parseObject(new String(plain, StandardCharsets.UTF_8));
                        byte[] jpeg = Base64.getDecoder().decode(MiniJson.str(frame, "data_b64"));
                        long frameTs = MiniJson.numLong(frame, "timestamp", 0L);
                        st.id = from;
                        st.latestJpeg = jpeg;
                        st.screenWidth = MiniJson.numInt(frame, "width", st.screenWidth);
                        st.screenHeight = MiniJson.numInt(frame, "height", st.screenHeight);
                        st.lastFrameAt = System.currentTimeMillis();
                        st.online = true;
                        st.e2eeActive = true;
                        if ("frame".equals(innerType) && conn != null && conn.isOpen()) {
                            final String ackTarget = from;
                            final long ackTs = frameTs;
                            final SimpleWsClient ackConn = conn;
                            featureExec.execute(() -> {
                                try {
                                    Map<String, Object> ackP = new LinkedHashMap<>();
                                    ackP.put("ts", ackTs);
                                    sendEnvelope(ackConn, "frame_ack", ackTarget, getEffectiveRoomId(), ackP);
                                } catch (Exception ignored) {}
                            });
                        }
                        if (observer != null) observer.onAgentFrameUpdated(from);
                    } else if ("permission_request".equals(innerType)) {
                        Map<String, Object> reqMap = MiniJson.parseObject(new String(plain, StandardCharsets.UTF_8));
                        String reqId = MiniJson.str(reqMap, "request_id");
                        if (!reqId.isEmpty() && seenPermissionIds.putIfAbsent(reqId, System.currentTimeMillis()) == null) {
                            PermissionRequestItem item = new PermissionRequestItem();
                            item.requestId = reqId;
                            String aid = MiniJson.str(reqMap, "agent_id");
                            item.agentId = aid.isEmpty() ? from : aid;
                            item.hostname = MiniJson.str(reqMap, "hostname");
                            item.username = MiniJson.str(reqMap, "username");
                            item.action = MiniJson.str(reqMap, "action");
                            item.reason = MiniJson.str(reqMap, "reason");
                            item.timestamp = MiniJson.str(reqMap, "timestamp");
                            AgentState st = agents.get(from);
                            if (item.hostname.isEmpty() && st != null) item.hostname = st.hostname;
                            if (item.username.isEmpty() && st != null) item.username = st.username;
                            PermissionListener pl = permissionListener;
                            if (pl != null) {
                                pl.onPermissionRequest(item);
                            }
                        }
                    }
                    break;
                }
                default:
                    break;
            }
        } catch (Exception ex) {
            if (observer != null) observer.onError("Protocol error: " + ex.getMessage());
        }
    }

    private void sendEnvelope(SimpleWsClient c, String type, String to, String room, Object payload) throws Exception {
        Map<String, Object> env = new LinkedHashMap<>();
        env.put("type", type);
        env.put("from", masterId);
        if (to != null && !to.isEmpty()) env.put("to", to);
        if (room != null && !room.isEmpty()) env.put("room", room);
        if (payload != null) env.put("payload", payload);
        c.sendText(MiniJson.stringify(env));
    }
}
