package com.bk.amuran;

import android.content.Context;
import android.content.SharedPreferences;
import android.os.Handler;
import android.os.Looper;
import com.bk.amuran.core.AmuranCrypto;
import com.bk.amuran.core.AmuranMasterClient;
import java.util.LinkedHashSet;
import java.util.Set;
import java.util.concurrent.CopyOnWriteArraySet;

/**
 * Holds the shared Android Master session cleanly across MainActivity and RemoteViewActivity.
 */
public final class MasterSessionManager implements AmuranMasterClient.Observer {

    private static final String PREFS_NAME = "amuran_master_v31_prefs";
    private static MasterSessionManager instance;

    private final Context appCtx;
    private final SharedPreferences prefs;
    private final Handler mainHandler = new Handler(Looper.getMainLooper());
    private final Set<AmuranMasterClient.Observer> listeners = new CopyOnWriteArraySet<>();
    private final AmuranMasterClient client;

    private String lastError = "";

    private MasterSessionManager(Context ctx) {
        this.appCtx = ctx.getApplicationContext();
        this.prefs = appCtx.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE);
        String savedId = prefs.getString("master_id", "");
        if (savedId.isEmpty()) {
            savedId = "android-master-" + Long.toHexString(System.currentTimeMillis() & 0xFFFFFL);
            prefs.edit().putString("master_id", savedId).apply();
        }
        this.client = new AmuranMasterClient(savedId, this);
        restoreSavedConfig();
    }

    public static synchronized MasterSessionManager get(Context ctx) {
        if (instance == null) {
            instance = new MasterSessionManager(ctx);
        }
        return instance;
    }

    public AmuranMasterClient getClient() {
        return client;
    }

    public void addListener(AmuranMasterClient.Observer obs) {
        if (obs != null) listeners.add(obs);
    }

    public void removeListener(AmuranMasterClient.Observer obs) {
        listeners.remove(obs);
    }

    public String getLastError() {
        return lastError;
    }

    private void restoreSavedConfig() {
        String keyName = prefs.getString("key_name", "");
        String privPem = prefs.getString("private_key_pem", "");
        String pubPem = prefs.getString("public_key_pem", "");
        String fp = prefs.getString("fingerprint", "");
        String roomId = prefs.getString("room_id", "");
        String roomSecret = prefs.getString("room_secret", "");
        String relayUrl = prefs.getString("relay_url", "");
        String location = prefs.getString("location", "Lab-01");

        if (!privPem.isEmpty()) {
            AmuranCrypto.MasterBundle b = new AmuranCrypto.MasterBundle();
            b.keyName = keyName.isEmpty() ? "master" : keyName;
            b.privateKeyPem = privPem;
            b.publicKeyPem = pubPem;
            b.fingerprint = fp;
            b.roomId = roomId;
            b.roomSecret = roomSecret;
            b.relayUrl = relayUrl;
            b.location = location;
            try {
                client.setIdentity(b);
            } catch (Exception ignored) {}
        }
        if (!relayUrl.isEmpty() || !roomId.isEmpty()) {
            client.configureTransport(relayUrl, roomId, roomSecret);
        }
        if (!privPem.isEmpty()) {
            client.startRelayLoop();
            reconnectKnownLanHosts();
        }
    }

    public synchronized void rememberLanHost(String ip) {
        if (!AmuranMasterClient.isNonLoopbackIp(ip)) return;
        Set<String> set = new LinkedHashSet<>(prefs.getStringSet("known_lan_hosts", new LinkedHashSet<>()));
        if (set.add(ip.trim())) {
            prefs.edit().putStringSet("known_lan_hosts", set).apply();
        }
    }

    public synchronized void forgetLanHost(String ip) {
        if (!AmuranMasterClient.isNonLoopbackIp(ip)) return;
        Set<String> set = new LinkedHashSet<>(prefs.getStringSet("known_lan_hosts", new LinkedHashSet<>()));
        if (set.remove(ip.trim())) {
            prefs.edit().putStringSet("known_lan_hosts", set).apply();
        }
    }

    public void reconnectKnownLanHosts() {
        Set<String> set = new LinkedHashSet<>(prefs.getStringSet("known_lan_hosts", new LinkedHashSet<>()));
        for (String ip : set) {
            if (AmuranMasterClient.isNonLoopbackIp(ip)) {
                client.connectLanAgent("", ip, 12100);
            }
        }
    }

    public void applyAndSaveBundle(AmuranCrypto.MasterBundle b) throws Exception {
        client.setIdentity(b);
        String effRelay = (b.relayUrl != null && !b.relayUrl.isEmpty()) ? b.relayUrl : prefs.getString("relay_url", "");
        prefs.edit()
                .putString("key_name", b.keyName)
                .putString("private_key_pem", b.privateKeyPem)
                .putString("public_key_pem", b.publicKeyPem)
                .putString("fingerprint", b.fingerprint)
                .putString("room_id", b.roomId)
                .putString("room_secret", b.roomSecret)
                .putString("relay_url", effRelay)
                .putString("location", b.location)
                .apply();
        client.configureTransport(effRelay, b.roomId, b.roomSecret);
        client.startRelayLoop();
    }

    public void saveTransportSettings(String relayUrl, String roomId, String roomSecret) {
        prefs.edit()
                .putString("relay_url", relayUrl != null ? relayUrl.trim() : "")
                .putString("room_id", roomId != null ? roomId.trim() : "")
                .putString("room_secret", roomSecret != null ? roomSecret.trim() : "")
                .apply();
        client.configureTransport(relayUrl, roomId, roomSecret);
        client.startRelayLoop();
    }

    @Override
    public void onRelayStatusChanged(boolean connected, String detail) {
        mainHandler.post(() -> {
            for (AmuranMasterClient.Observer obs : listeners) obs.onRelayStatusChanged(connected, detail);
        });
    }

    @Override
    public void onAgentsChanged() {
        for (AmuranMasterClient.AgentState st : client.getAgentsSnapshot()) {
            if (st.online && AmuranMasterClient.isNonLoopbackIp(st.localIp) && "lan".equals(st.connectionMode)) {
                rememberLanHost(st.localIp);
            }
        }
        mainHandler.post(() -> {
            for (AmuranMasterClient.Observer obs : listeners) obs.onAgentsChanged();
        });
    }

    @Override
    public void onAgentFrameUpdated(String agentId) {
        mainHandler.post(() -> {
            for (AmuranMasterClient.Observer obs : listeners) obs.onAgentFrameUpdated(agentId);
        });
    }

    @Override
    public void onError(String message) {
        lastError = message != null ? message : "";
        mainHandler.post(() -> {
            for (AmuranMasterClient.Observer obs : listeners) obs.onError(lastError);
        });
    }
}
