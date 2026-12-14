package com.bk.amuran;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Context;
import android.content.SharedPreferences;
import android.net.ConnectivityManager;
import android.net.Network;
import android.os.Handler;
import android.os.Looper;
import android.widget.Toast;
import com.bk.amuran.core.AmuranCrypto;
import com.bk.amuran.core.AmuranMasterClient;
import com.bk.amuran.core.MiniJson;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.CopyOnWriteArraySet;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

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
    private final Set<AmuranMasterClient.Observer> directFrameListeners = new CopyOnWriteArraySet<>();
    private final AmuranMasterClient client;
    private final ExecutorService bgExec = Executors.newSingleThreadExecutor();
    private boolean sawInitialNetwork = false;
    private Runnable networkRefreshTask;

    private String lastError = "";
    private Activity activePermActivity = null;
    private final List<AmuranMasterClient.PermissionRequestItem> pendingPermissions = new ArrayList<>();
    private final Map<String, AlertDialog> activePermDialogs = new LinkedHashMap<>();

    private MasterSessionManager(Context ctx) {
        this.appCtx = ctx.getApplicationContext();
        this.prefs = appCtx.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE);
        String savedId = prefs.getString("master_id", "");
        if (savedId.isEmpty()) {
            savedId = "android-master-" + Long.toHexString(System.currentTimeMillis() & 0xFFFFFL);
            prefs.edit().putString("master_id", savedId).apply();
        }
        this.client = new AmuranMasterClient(savedId, this);
        this.client.setActiveWatchQuality(prefs.getString("watch_quality", "auto"));
        this.client.setPermissionListener(this::enqueuePermissionRequest);
        this.networkRefreshTask = () -> {
            client.onNetworkChanged();
            if (client.getIdentity() != null) {
                reconnectKnownLanHosts();
                bgExec.execute(client::scanLanAgentsSync);
            }
        };
        restoreSavedConfig();
        registerNetworkMonitor();
    }

    private void registerNetworkMonitor() {
        try {
            ConnectivityManager cm = (ConnectivityManager) appCtx.getSystemService(Context.CONNECTIVITY_SERVICE);
            if (cm == null) return;
            cm.registerDefaultNetworkCallback(new ConnectivityManager.NetworkCallback() {
                @Override
                public void onAvailable(Network network) {
                    if (!sawInitialNetwork) {
                        sawInitialNetwork = true;
                        return;
                    }
                    mainHandler.removeCallbacks(networkRefreshTask);
                    mainHandler.postDelayed(networkRefreshTask, 450);
                }

                @Override
                public void onLost(Network network) {
                    mainHandler.removeCallbacks(networkRefreshTask);
                    mainHandler.postDelayed(networkRefreshTask, 450);
                }
            });
        } catch (Exception ignored) {}
    }

    private File identityBackupFile() {
        return new File(appCtx.getFilesDir(), "amuran_master_identity.amuranmaster");
    }

    private void saveIdentityBackupFile(AmuranCrypto.MasterBundle b, String effRelay) {
        if (b == null || b.privateKeyPem == null || b.privateKeyPem.isEmpty()) return;
        try {
            Map<String, Object> doc = new LinkedHashMap<>();
            doc.put("format", "amuran-master-v1");
            doc.put("key_name", b.keyName);
            doc.put("private_key_pem", b.privateKeyPem);
            doc.put("public_key_pem", b.publicKeyPem);
            doc.put("fingerprint", b.fingerprint);
            doc.put("room_id", b.roomId);
            doc.put("room_secret", b.roomSecret);
            doc.put("relay_url", effRelay != null ? effRelay : "");
            doc.put("location", b.location != null ? b.location : "Lab-01");
            try (FileOutputStream fos = new FileOutputStream(identityBackupFile())) {
                fos.write(MiniJson.stringify(doc).getBytes(StandardCharsets.UTF_8));
            }
        } catch (Exception ignored) {}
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

    public void addDirectFrameListener(AmuranMasterClient.Observer obs) {
        if (obs != null) directFrameListeners.add(obs);
    }

    public void removeDirectFrameListener(AmuranMasterClient.Observer obs) {
        directFrameListeners.remove(obs);
    }

    public String getLastError() {
        return lastError;
    }

    public String getWatchQuality() {
        return client.getActiveWatchQuality();
    }

    public void setWatchQuality(String qualityMode) {
        client.setActiveWatchQuality(qualityMode);
        prefs.edit().putString("watch_quality", client.getActiveWatchQuality()).apply();
    }

    public void attachPermissionUi(Activity activity) {
        mainHandler.post(() -> {
            activePermActivity = activity;
            drainPendingPermissions();
        });
    }

    public void detachPermissionUi(Activity activity) {
        mainHandler.post(() -> {
            if (activePermActivity == activity) {
                activePermActivity = null;
            }
        });
    }

    private void enqueuePermissionRequest(AmuranMasterClient.PermissionRequestItem item) {
        if (item == null) return;
        AmuranMasterService.postPermissionNotification(
                appCtx, item.agentId, item.requestId, item.hostname, item.username, item.action);
        mainHandler.post(() -> {
            pendingPermissions.add(item);
            drainPendingPermissions();
        });
    }

    public void resolvePermissionDecision(String agentId, String requestId, boolean approved) {
        client.respondPermission(
                agentId,
                requestId,
                approved,
                approved ? "Approved by Android Master" : "Denied by Android Master");
        AmuranMasterService.cancelPermissionNotification(appCtx, requestId);
        mainHandler.post(() -> {
            for (int i = pendingPermissions.size() - 1; i >= 0; i--) {
                if (requestId.equals(pendingPermissions.get(i).requestId)) {
                    pendingPermissions.remove(i);
                }
            }
            AlertDialog dlg = activePermDialogs.remove(requestId);
            if (dlg != null && dlg.isShowing()) {
                try { dlg.dismiss(); } catch (Exception ignored) {}
            }
        });
    }

    private void drainPendingPermissions() {
        Activity act = activePermActivity;
        if (act == null || act.isFinishing() || act.isDestroyed()) return;
        while (!pendingPermissions.isEmpty()) {
            AmuranMasterClient.PermissionRequestItem item = pendingPermissions.remove(0);
            showPermissionDialog(act, item);
        }
    }

    private void showPermissionDialog(Activity act, AmuranMasterClient.PermissionRequestItem req) {
        String host = (req.hostname != null && !req.hostname.isEmpty()) ? req.hostname : req.agentId;
        String user = (req.username != null && !req.username.isEmpty()) ? req.username : "Student";
        String action = (req.action != null && !req.action.isEmpty()) ? req.action.toUpperCase() : "UNINSTALL";
        String reason = (req.reason != null && !req.reason.isEmpty()) ? req.reason : "Student requested approval";

        AlertDialog dlg = new AlertDialog.Builder(act)
                .setTitle("Master Permission Required")
                .setMessage("Computer: " + host + "\nUser: " + user + "\nRequested Action: " + action
                        + "\nReason: " + reason + "\n\nApprove this request?")
                .setCancelable(false)
                .setPositiveButton("Approve " + action, (d, w) -> {
                    resolvePermissionDecision(req.agentId, req.requestId, true);
                    Toast.makeText(act, "Approved " + action + " for " + host, Toast.LENGTH_SHORT).show();
                })
                .setNegativeButton("Deny", (d, w) -> {
                    resolvePermissionDecision(req.agentId, req.requestId, false);
                    Toast.makeText(act, "Denied " + action + " for " + host, Toast.LENGTH_SHORT).show();
                })
                .create();
        activePermDialogs.put(req.requestId, dlg);
        dlg.setOnDismissListener(d -> activePermDialogs.remove(req.requestId));
        dlg.show();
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

        if (privPem.isEmpty() && identityBackupFile().exists()) {
            try (FileInputStream fis = new FileInputStream(identityBackupFile())) {
                byte[] buf = new byte[(int) Math.min(256 * 1024, identityBackupFile().length())];
                int n = fis.read(buf);
                if (n > 0) {
                    AmuranCrypto.MasterBundle fb = AmuranCrypto.parseMasterBundle(new String(buf, 0, n, StandardCharsets.UTF_8), "");
                    keyName = fb.keyName;
                    privPem = fb.privateKeyPem;
                    pubPem = fb.publicKeyPem;
                    fp = fb.fingerprint;
                    roomId = fb.roomId;
                    roomSecret = fb.roomSecret;
                    if (relayUrl.isEmpty()) relayUrl = fb.relayUrl;
                    location = fb.location;
                }
            } catch (Exception ignored) {}
        }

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
        if (privPem.isEmpty() && identityBackupFile().exists()) {
            try (FileInputStream fis = new FileInputStream(identityBackupFile())) {
                byte[] buf = new byte[(int) Math.min(256 * 1024, identityBackupFile().length())];
                int n = fis.read(buf);
                if (n > 0) {
                    AmuranCrypto.MasterBundle fb = AmuranCrypto.parseMasterBundle(new String(buf, 0, n, StandardCharsets.UTF_8), "");
                    keyName = fb.keyName;
                    privPem = fb.privateKeyPem;
                    pubPem = fb.publicKeyPem;
                    fp = fb.fingerprint;
                    roomId = fb.roomId;
                    roomSecret = fb.roomSecret;
                    if (relayUrl.isEmpty()) relayUrl = fb.relayUrl;
                    location = fb.location;
                }
            } catch (Exception ignored) {}
        }

        if (!privPem.isEmpty()) {
            AmuranMasterService.ensureStarted(appCtx);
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
        saveIdentityBackupFile(b, effRelay);
        AmuranMasterService.ensureStarted(appCtx);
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
        AmuranCrypto.MasterBundle cur = client.getIdentity();
        if (cur != null) saveIdentityBackupFile(cur, relayUrl);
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
            for (AmuranMasterClient.Observer obs : directFrameListeners) obs.onAgentsChanged();
        });
    }

    @Override
    public void onAgentFrameUpdated(String agentId) {
        for (AmuranMasterClient.Observer obs : directFrameListeners) {
            obs.onAgentFrameUpdated(agentId);
        }
        if (!listeners.isEmpty()) {
            mainHandler.post(() -> {
                for (AmuranMasterClient.Observer obs : listeners) obs.onAgentFrameUpdated(agentId);
            });
        }
    }

    @Override
    public void onError(String message) {
        lastError = message != null ? message : "";
        mainHandler.post(() -> {
            for (AmuranMasterClient.Observer obs : listeners) obs.onError(lastError);
        });
    }
}
