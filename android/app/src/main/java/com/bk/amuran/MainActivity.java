package com.bk.amuran;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Intent;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.graphics.Typeface;
import android.net.Uri;
import android.os.Bundle;
import android.text.Editable;
import android.text.InputType;
import android.text.TextWatcher;
import android.view.Gravity;
import android.view.View;
import android.widget.Button;
import android.widget.EditText;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;
import com.bk.amuran.core.AmuranCrypto;
import com.bk.amuran.core.AmuranMasterClient;
import com.bk.amuran.core.MiniJson;
import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.concurrent.Executors;

/**
 * AMURAN Monitor v3.1 Android Console — Strictly View-Only Master Role.
 * Uses Android Storage Access Framework (SAF) for zero-permission file import/export.
 */
public final class MainActivity extends Activity implements AmuranMasterClient.Observer {

    private static final int REQ_IMPORT_DOC = 1001;
    private static final int REQ_EXPORT_AUTH = 1002;

    private MasterSessionManager mgr;
    private TextView relayBadge;
    private TextView e2eeBadge;
    private TextView keyBadge;

    private LinearLayout pageMonitor;
    private LinearLayout pageKeys;
    private LinearLayout pageNetwork;
    private Button navMonitorBtn;
    private Button navKeysBtn;
    private Button navNetworkBtn;

    private EditText searchInput;
    private LinearLayout agentsHost;

    private TextView identitySummaryView;
    private EditText newKeyInput;
    private EditText newLocationInput;
    private EditText exportPwInput;
    private String pendingOnboardingJson = "";

    private EditText relayUrlInput;
    private EditText roomIdInput;
    private EditText roomSecretInput;
    private EditText directLanHostInput;
    private EditText directLanPortInput;
    private TextView lanScanResultView;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        mgr = MasterSessionManager.get(this);

        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setBackgroundColor(AmuranUiKit.BG);

        root.addView(buildHeader());

        ScrollView scroller = new ScrollView(this);
        scroller.setFillViewport(true);
        LinearLayout contentWrap = new LinearLayout(this);
        contentWrap.setOrientation(LinearLayout.VERTICAL);
        int pad = AmuranUiKit.dp(this, 12);
        contentWrap.setPadding(pad, pad, pad, pad);

        pageMonitor = buildMonitorPage();
        pageKeys = buildKeysPage();
        pageNetwork = buildNetworkPage();

        contentWrap.addView(pageMonitor);
        contentWrap.addView(pageKeys);
        contentWrap.addView(pageNetwork);
        scroller.addView(contentWrap);

        LinearLayout.LayoutParams scrollLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f);
        root.addView(scroller, scrollLp);

        root.addView(buildBottomNav());
        setContentView(root);

        switchTab(0);
        refreshAllUi();
    }

    @Override
    protected void onResume() {
        super.onResume();
        mgr.addListener(this);
        refreshAllUi();
    }

    @Override
    protected void onPause() {
        mgr.removeListener(this);
        super.onPause();
    }

    private View buildHeader() {
        LinearLayout hdr = new LinearLayout(this);
        hdr.setOrientation(LinearLayout.VERTICAL);
        hdr.setBackgroundColor(AmuranUiKit.PANEL);
        int p = AmuranUiKit.dp(this, 12);
        hdr.setPadding(p, p, p, AmuranUiKit.dp(this, 10));

        LinearLayout topRow = new LinearLayout(this);
        topRow.setOrientation(LinearLayout.HORIZONTAL);
        topRow.setGravity(Gravity.CENTER_VERTICAL);

        ImageView logo = new ImageView(this);
        logo.setImageResource(R.mipmap.ic_launcher);
        LinearLayout.LayoutParams logoLp = new LinearLayout.LayoutParams(
                AmuranUiKit.dp(this, 34), AmuranUiKit.dp(this, 34));
        logoLp.rightMargin = AmuranUiKit.dp(this, 10);
        topRow.addView(logo, logoLp);

        LinearLayout titleCol = new LinearLayout(this);
        titleCol.setOrientation(LinearLayout.VERTICAL);
        TextView appTitle = new TextView(this);
        appTitle.setText("AMURAN Monitor");
        appTitle.setTextColor(AmuranUiKit.TEXT);
        appTitle.setTextSize(17);
        appTitle.setTypeface(Typeface.DEFAULT_BOLD);

        TextView subTitle = new TextView(this);
        subTitle.setText("ANDROID MASTER · VIEW-ONLY · v3.1 · BY BK");
        subTitle.setTextColor(AmuranUiKit.MUTED);
        subTitle.setTextSize(10.5f);
        titleCol.addView(appTitle);
        titleCol.addView(subTitle);
        topRow.addView(titleCol, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));

        TextView viewPill = AmuranUiKit.makeBadge(this, "VIEW ONLY", "ok");
        topRow.addView(viewPill);
        hdr.addView(topRow);

        LinearLayout badgesRow = new LinearLayout(this);
        badgesRow.setOrientation(LinearLayout.HORIZONTAL);
        LinearLayout.LayoutParams brLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        brLp.topMargin = AmuranUiKit.dp(this, 8);
        badgesRow.setLayoutParams(brLp);

        relayBadge = AmuranUiKit.makeBadge(this, "Relay: Idle", "neutral");
        keyBadge = AmuranUiKit.makeBadge(this, "Key: None", "warn");
        e2eeBadge = AmuranUiKit.makeBadge(this, "AES-256-GCM", "ok");

        LinearLayout.LayoutParams bp1 = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        bp1.rightMargin = AmuranUiKit.dp(this, 6);
        badgesRow.addView(relayBadge, bp1);

        LinearLayout.LayoutParams bp2 = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        bp2.rightMargin = AmuranUiKit.dp(this, 6);
        badgesRow.addView(keyBadge, bp2);

        badgesRow.addView(e2eeBadge);
        hdr.addView(badgesRow);

        View divider = new View(this);
        divider.setBackgroundColor(AmuranUiKit.BORDER);
        hdr.addView(divider, new LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 1));
        return hdr;
    }

    private LinearLayout buildMonitorPage() {
        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);

        LinearLayout bar = AmuranUiKit.makeCard(this);
        searchInput = AmuranUiKit.makeInput(this, "Filter student hostname, user, IP, or location...", "");
        searchInput.addTextChangedListener(new TextWatcher() {
            @Override public void beforeTextChanged(CharSequence s, int start, int count, int after) {}
            @Override public void onTextChanged(CharSequence s, int start, int before, int count) { refreshAgentsList(); }
            @Override public void afterTextChanged(Editable s) {}
        });
        bar.addView(searchInput);

        LinearLayout actRow = new LinearLayout(this);
        actRow.setOrientation(LinearLayout.HORIZONTAL);
        Button scanBtn = AmuranUiKit.makeButton(this, "Scan Class Wi-Fi (LAN)", true, v -> runLanScan());
        Button wakeBtn = AmuranUiKit.makeButton(this, "Refresh Previews", false, v -> {
            for (AmuranMasterClient.AgentState st : mgr.getClient().getAgentsSnapshot()) {
                if (st.online && st.e2eeActive) {
                    mgr.getClient().requestScreenshot(st.id);
                }
            }
            Toast.makeText(this, "Requested encrypted snapshots", Toast.LENGTH_SHORT).show();
        });
        LinearLayout.LayoutParams lp1 = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        lp1.rightMargin = AmuranUiKit.dp(this, 8);
        actRow.addView(scanBtn, lp1);
        actRow.addView(wakeBtn, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        bar.addView(actRow);
        page.addView(bar);

        agentsHost = new LinearLayout(this);
        agentsHost.setOrientation(LinearLayout.VERTICAL);
        page.addView(agentsHost);
        return page;
    }

    private LinearLayout buildKeysPage() {
        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);

        LinearLayout importCard = AmuranUiKit.makeCard(this);
        importCard.addView(AmuranUiKit.makeSectionTitle(this, "1. Pair Android Master (.amuranmaster or .pem)"));
        importCard.addView(AmuranUiKit.makeMutedText(this,
                "In PC AMURAN Configurator -> Onboarding -> Export Android Bundle (.amuranmaster), transfer the file to your phone and pick it here. Uses Android Document Picker (zero storage permission needed).", 12));
        Button pickBtn = AmuranUiKit.makeButton(this, "Import .amuranmaster or Master .pem...", true, v -> pickKeyDocument());
        LinearLayout.LayoutParams pLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        pLp.topMargin = AmuranUiKit.dp(this, 10);
        importCard.addView(pickBtn, pLp);

        identitySummaryView = AmuranUiKit.makeMutedText(this, "No Master identity loaded yet.", 12);
        LinearLayout.LayoutParams idLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        idLp.topMargin = AmuranUiKit.dp(this, 10);
        importCard.addView(identitySummaryView, idLp);
        page.addView(importCard);

        LinearLayout genCard = AmuranUiKit.makeCard(this);
        genCard.addView(AmuranUiKit.makeSectionTitle(this, "2. Or Generate New Identity & Export Student Key"));
        genCard.addView(AmuranUiKit.makeMutedText(this,
                "Generate an RSA-4096 Master key right on Android and export an encrypted .amuranauth file for Student PCs.", 12));
        newKeyInput = AmuranUiKit.makeInput(this, "Key name (e.g. classroom1)", "classroom1");
        newLocationInput = AmuranUiKit.makeInput(this, "Classroom / Location", "Lab-01");
        exportPwInput = AmuranUiKit.makeInput(this, "Student import password (recommended)", "");
        exportPwInput.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        genCard.addView(newKeyInput);
        genCard.addView(newLocationInput);
        genCard.addView(exportPwInput);

        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.HORIZONTAL);
        Button genBtn = AmuranUiKit.makeButton(this, "Generate Key", false, v -> generateAndroidKey());
        Button expBtn = AmuranUiKit.makeButton(this, "Save .amuranauth...", true, v -> exportOnboardingDoc());
        LinearLayout.LayoutParams lpA = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        lpA.rightMargin = AmuranUiKit.dp(this, 8);
        row.addView(genBtn, lpA);
        row.addView(expBtn, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        genCard.addView(row);
        page.addView(genCard);

        return page;
    }

    private LinearLayout buildNetworkPage() {
        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);

        LinearLayout relayCard = AmuranUiKit.makeCard(this);
        relayCard.addView(AmuranUiKit.makeSectionTitle(this, "Relay & Cross-ISP Connection"));
        relayCard.addView(AmuranUiKit.makeMutedText(this,
                "Use wss://...trycloudflare.com for different networks without phone VPN, ws://100.x.x.x:8443 with Tailscale Android, or ws://192.168.x.x:8443 on campus Wi-Fi.", 12));
        relayUrlInput = AmuranUiKit.makeInput(this, "Relay URL (e.g. wss://...trycloudflare.com)", "");
        roomIdInput = AmuranUiKit.makeInput(this, "Room ID (defaults to key SHA-256 fingerprint)", "");
        roomSecretInput = AmuranUiKit.makeInput(this, "Room Admission Secret (HMAC isolation)", "");
        relayCard.addView(relayUrlInput);
        relayCard.addView(roomIdInput);
        relayCard.addView(roomSecretInput);
        relayCard.addView(AmuranUiKit.makeButton(this, "Save & Connect Relay", true, v -> {
            mgr.saveTransportSettings(
                    relayUrlInput.getText().toString(),
                    roomIdInput.getText().toString(),
                    roomSecretInput.getText().toString());
            Toast.makeText(this, "Connecting to AMURAN Relay...", Toast.LENGTH_SHORT).show();
            refreshHeaderBadges();
        }));
        page.addView(relayCard);

        LinearLayout lanCard = AmuranUiKit.makeCard(this);
        lanCard.addView(AmuranUiKit.makeSectionTitle(this, "Direct Class Wi-Fi / Tailscale Host"));
        directLanHostInput = AmuranUiKit.makeInput(this, "Student PC IP (e.g. 192.168.1.25 or 100.x.y.z)", "");
        directLanPortInput = AmuranUiKit.makeInput(this, "Port (default 12100)", "12100");
        directLanPortInput.setInputType(InputType.TYPE_CLASS_NUMBER);
        lanCard.addView(directLanHostInput);
        lanCard.addView(directLanPortInput);
        LinearLayout lanBtns = new LinearLayout(this);
        lanBtns.setOrientation(LinearLayout.HORIZONTAL);
        Button connectLanBtn = AmuranUiKit.makeButton(this, "Connect IP Directly", true, v -> {
            String host = directLanHostInput.getText().toString().trim();
            int port = 12100;
            try { port = Integer.parseInt(directLanPortInput.getText().toString().trim()); } catch (Exception ignored) {}
            if (host.isEmpty()) {
                Toast.makeText(this, "Enter Student PC IP", Toast.LENGTH_SHORT).show();
                return;
            }
            mgr.getClient().connectLanAgent("", host, port);
            Toast.makeText(this, "Dialing " + host + ":" + port + "...", Toast.LENGTH_SHORT).show();
        });
        Button scanBtn = AmuranUiKit.makeButton(this, "UDP Scan (:12101)", false, v -> runLanScan());
        LinearLayout.LayoutParams lba = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        lba.rightMargin = AmuranUiKit.dp(this, 8);
        lanBtns.addView(connectLanBtn, lba);
        lanBtns.addView(scanBtn, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        lanCard.addView(lanBtns);
        lanScanResultView = AmuranUiKit.makeMutedText(this, "", 11.5f);
        LinearLayout.LayoutParams srLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        srLp.topMargin = AmuranUiKit.dp(this, 8);
        lanCard.addView(lanScanResultView, srLp);
        page.addView(lanCard);

        LinearLayout aboutCard = AmuranUiKit.makeCard(this);
        aboutCard.addView(AmuranUiKit.makeSectionTitle(this, "AMURAN Monitor v3.1 (Android View-Only Master)"));
        aboutCard.addView(AmuranUiKit.makeMutedText(this,
                "Developed by BK · Reference Architecture: Veyon (https://github.com/veyon/veyon, GPLv2)\n"
                        + "Permissions: INTERNET & ACCESS_NETWORK_STATE only (Zero storage/camera/location prompts).\n"
                        + "Security: RSA-4096 challenge signature + Ephemeral ECDH P-256 + AES-256-GCM E2EE · Strict View-Only Mode.",
                11.5f));
        page.addView(aboutCard);
        return page;
    }

    private View buildBottomNav() {
        LinearLayout nav = new LinearLayout(this);
        nav.setOrientation(LinearLayout.HORIZONTAL);
        nav.setBackgroundColor(AmuranUiKit.PANEL);
        int p = AmuranUiKit.dp(this, 8);
        nav.setPadding(p, p, p, p);

        navMonitorBtn = AmuranUiKit.makeButton(this, "Monitor", true, v -> switchTab(0));
        navKeysBtn = AmuranUiKit.makeButton(this, "Keys & Pair", false, v -> switchTab(1));
        navNetworkBtn = AmuranUiKit.makeButton(this, "Relay & LAN", false, v -> switchTab(2));

        LinearLayout.LayoutParams lp1 = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        lp1.rightMargin = AmuranUiKit.dp(this, 6);
        LinearLayout.LayoutParams lp2 = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        lp2.rightMargin = AmuranUiKit.dp(this, 6);
        nav.addView(navMonitorBtn, lp1);
        nav.addView(navKeysBtn, lp2);
        nav.addView(navNetworkBtn, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        return nav;
    }

    private void switchTab(int idx) {
        pageMonitor.setVisibility(idx == 0 ? View.VISIBLE : View.GONE);
        pageKeys.setVisibility(idx == 1 ? View.VISIBLE : View.GONE);
        pageNetwork.setVisibility(idx == 2 ? View.VISIBLE : View.GONE);
        styleNavBtn(navMonitorBtn, idx == 0);
        styleNavBtn(navKeysBtn, idx == 1);
        styleNavBtn(navNetworkBtn, idx == 2);
    }

    private void styleNavBtn(Button b, boolean active) {
        b.setTextColor(active ? 0xFF04140D : AmuranUiKit.TEXT);
        b.setBackground(AmuranUiKit.boxBg(
                active ? AmuranUiKit.ACCENT : AmuranUiKit.PANEL2,
                active ? AmuranUiKit.ACCENT : AmuranUiKit.BORDER, 7, this));
    }

    private void refreshAllUi() {
        refreshHeaderBadges();
        refreshIdentityCard();
        refreshNetworkFields();
        refreshAgentsList();
    }

    private void refreshHeaderBadges() {
        AmuranMasterClient cl = mgr.getClient();
        if (cl.isRelayConnected()) {
            relayBadge.setText("Relay: Connected");
            AmuranUiKit.styleBadge(this, relayBadge, "ok");
        } else if (cl.getRelayUrl().isEmpty()) {
            relayBadge.setText("Relay: LAN/Local");
            AmuranUiKit.styleBadge(this, relayBadge, "neutral");
        } else {
            relayBadge.setText("Relay: Connecting");
            AmuranUiKit.styleBadge(this, relayBadge, "warn");
        }

        AmuranCrypto.MasterBundle id = cl.getIdentity();
        if (id != null && !id.keyName.isEmpty()) {
            keyBadge.setText("Key: " + id.keyName);
            AmuranUiKit.styleBadge(this, keyBadge, "ok");
        } else {
            keyBadge.setText("Key: Import Needed");
            AmuranUiKit.styleBadge(this, keyBadge, "warn");
        }
    }

    private void refreshIdentityCard() {
        AmuranCrypto.MasterBundle id = mgr.getClient().getIdentity();
        if (id == null || id.privateKeyPem.isEmpty()) {
            identitySummaryView.setText("No Master identity loaded yet. Tap 'Import .amuranmaster or Master .pem...' above.");
            return;
        }
        String shortFp = id.fingerprint.length() > 16 ? id.fingerprint.substring(0, 16) + "..." : id.fingerprint;
        identitySummaryView.setText(
                "Active Key: " + id.keyName + " (RSA-4096 · VIEW-ONLY MASTER)\n"
                        + "Fingerprint: " + shortFp + "\n"
                        + "Room ID: " + id.roomId + "\n"
                        + "HMAC Room Secret: " + (id.roomSecret.isEmpty() ? "(none)" : "Bound (256-bit)") + "\n"
                        + "Master Station ID: " + mgr.getClient().getMasterId());
    }

    private void refreshNetworkFields() {
        AmuranMasterClient cl = mgr.getClient();
        if (relayUrlInput.getText().toString().isEmpty() && !cl.getRelayUrl().isEmpty()) {
            relayUrlInput.setText(cl.getRelayUrl());
        }
        if (roomIdInput.getText().toString().isEmpty() && !cl.getEffectiveRoomId().isEmpty()) {
            roomIdInput.setText(cl.getEffectiveRoomId());
        }
        if (roomSecretInput.getText().toString().isEmpty() && !cl.getEffectiveRoomSecret().isEmpty()) {
            roomSecretInput.setText(cl.getEffectiveRoomSecret());
        }
    }

    private void refreshAgentsList() {
        agentsHost.removeAllViews();
        String q = searchInput.getText().toString().trim().toLowerCase(Locale.ROOT);
        List<AmuranMasterClient.AgentState> list = mgr.getClient().getAgentsSnapshot();
        int shown = 0;

        for (AmuranMasterClient.AgentState st : list) {
            String hay = (st.hostname + " " + st.username + " " + st.localIp + " " + st.location).toLowerCase(Locale.ROOT);
            if (!q.isEmpty() && !hay.contains(q)) continue;
            shown++;
            agentsHost.addView(buildStudentCard(st));
        }

        if (shown == 0) {
            LinearLayout empty = AmuranUiKit.makeCard(this);
            empty.addView(AmuranUiKit.makeSectionTitle(this, "No Student PCs Connected Yet"));
            empty.addView(AmuranUiKit.makeMutedText(this,
                    mgr.getClient().getIdentity() == null
                            ? "1) Open 'Keys & Pair' tab -> import .amuranmaster exported from PC AMURAN Configurator.\n2) Student PCs using the matching .amuranauth key will appear automatically for View-Only monitoring."
                            : "Tap 'Scan Class Wi-Fi (LAN)' on classroom Wi-Fi, or configure your Relay URL under 'Relay & LAN' for Cross-ISP monitoring.",
                    12.5f));
            agentsHost.addView(empty);
        }
    }

    private View buildStudentCard(AmuranMasterClient.AgentState st) {
        LinearLayout card = AmuranUiKit.makeCard(this);

        if (st.latestJpeg != null && st.latestJpeg.length > 0) {
            Bitmap bmp = BitmapFactory.decodeByteArray(st.latestJpeg, 0, st.latestJpeg.length);
            if (bmp != null) {
                ImageView thumb = new ImageView(this);
                thumb.setImageBitmap(bmp);
                thumb.setScaleType(ImageView.ScaleType.CENTER_CROP);
                LinearLayout.LayoutParams tLp = new LinearLayout.LayoutParams(
                        LinearLayout.LayoutParams.MATCH_PARENT, AmuranUiKit.dp(this, 165));
                tLp.bottomMargin = AmuranUiKit.dp(this, 10);
                card.addView(thumb, tLp);
            }
        }

        TextView nameTv = new TextView(this);
        nameTv.setText((st.hostname.isEmpty() ? st.id : st.hostname) + " · " + st.username);
        nameTv.setTextColor(AmuranUiKit.TEXT);
        nameTv.setTextSize(15);
        nameTv.setTypeface(Typeface.DEFAULT_BOLD);
        card.addView(nameTv);

        TextView metaTv = AmuranUiKit.makeMutedText(this,
                st.os + " · " + st.location + " · " + (st.localIp.isEmpty() ? st.tailscaleIp : st.localIp), 12);
        LinearLayout.LayoutParams mLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        mLp.bottomMargin = AmuranUiKit.dp(this, 8);
        card.addView(metaTv, mLp);

        LinearLayout pillRow = new LinearLayout(this);
        pillRow.setOrientation(LinearLayout.HORIZONTAL);
        TextView onlinePill = AmuranUiKit.makeBadge(this, st.online ? "ONLINE" : "OFFLINE", st.online ? "ok" : "warn");
        TextView e2eePill = AmuranUiKit.makeBadge(this, st.e2eeActive ? "E2EE · AES-256" : "HANDSHAKING", st.e2eeActive ? "ok" : "neutral");
        TextView modePill = AmuranUiKit.makeBadge(this, st.connectionMode.toUpperCase(Locale.ROOT), "neutral");
        LinearLayout.LayoutParams p1 = new LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        p1.rightMargin = AmuranUiKit.dp(this, 6);
        LinearLayout.LayoutParams p2 = new LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        p2.rightMargin = AmuranUiKit.dp(this, 6);
        pillRow.addView(onlinePill, p1);
        pillRow.addView(e2eePill, p2);
        pillRow.addView(modePill);
        LinearLayout.LayoutParams prLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        prLp.bottomMargin = AmuranUiKit.dp(this, 10);
        card.addView(pillRow, prLp);

        LinearLayout btnRow = new LinearLayout(this);
        btnRow.setOrientation(LinearLayout.HORIZONTAL);
        Button viewBtn = AmuranUiKit.makeButton(this, "View Full Screen (View Only)", true, v -> {
            Intent it = new Intent(MainActivity.this, RemoteViewActivity.class);
            it.putExtra(RemoteViewActivity.EXTRA_AGENT_ID, st.id);
            startActivity(it);
        });
        Button snapBtn = AmuranUiKit.makeButton(this, "Refresh", false, v -> mgr.getClient().requestScreenshot(st.id));
        LinearLayout.LayoutParams b1 = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        b1.rightMargin = AmuranUiKit.dp(this, 8);
        btnRow.addView(viewBtn, b1);
        btnRow.addView(snapBtn);
        card.addView(btnRow);

        return card;
    }

    private void pickKeyDocument() {
        Intent it = new Intent(Intent.ACTION_OPEN_DOCUMENT);
        it.addCategory(Intent.CATEGORY_OPENABLE);
        it.setType("*/*");
        startActivityForResult(it, REQ_IMPORT_DOC);
    }

    private void runLanScan() {
        Toast.makeText(this, "Scanning class subnet (:12101)...", Toast.LENGTH_SHORT).show();
        Executors.newSingleThreadExecutor().execute(() -> {
            List<Map<String, Object>> found = mgr.getClient().scanLanAgentsSync();
            runOnUiThread(() -> {
                String msg = "LAN UDP scan found " + found.size() + " AMURAN Student PC(s).";
                if (lanScanResultView != null) lanScanResultView.setText(msg);
                Toast.makeText(this, msg, Toast.LENGTH_SHORT).show();
                refreshAgentsList();
            });
        });
    }

    private void generateAndroidKey() {
        String keyName = newKeyInput.getText().toString().trim();
        String loc = newLocationInput.getText().toString().trim();
        if (keyName.isEmpty()) {
            Toast.makeText(this, "Enter key name first", Toast.LENGTH_SHORT).show();
            return;
        }
        Toast.makeText(this, "Generating RSA-4096 keypair...", Toast.LENGTH_SHORT).show();
        Executors.newSingleThreadExecutor().execute(() -> {
            try {
                AmuranCrypto.MasterBundle b = AmuranCrypto.generateNewMasterIdentity(keyName, loc);
                b.relayUrl = mgr.getClient().getRelayUrl();
                mgr.applyAndSaveBundle(b);
                runOnUiThread(() -> {
                    Toast.makeText(this, "Generated & activated RSA-4096 Master key: " + b.keyName, Toast.LENGTH_LONG).show();
                    refreshAllUi();
                });
            } catch (Exception ex) {
                runOnUiThread(() -> Toast.makeText(this, "Keygen failed: " + ex.getMessage(), Toast.LENGTH_LONG).show());
            }
        });
    }

    private void exportOnboardingDoc() {
        AmuranCrypto.MasterBundle id = mgr.getClient().getIdentity();
        if (id == null || id.privateKeyPem.isEmpty()) {
            Toast.makeText(this, "Import or generate a Master key first", Toast.LENGTH_SHORT).show();
            return;
        }
        try {
            pendingOnboardingJson = AmuranCrypto.createStudentOnboardingJson(
                    id, mgr.getClient().getRelayUrl(), exportPwInput.getText().toString());
            Intent it = new Intent(Intent.ACTION_CREATE_DOCUMENT);
            it.addCategory(Intent.CATEGORY_OPENABLE);
            it.setType("application/json");
            it.putExtra(Intent.EXTRA_TITLE, id.keyName + ".amuranauth");
            startActivityForResult(it, REQ_EXPORT_AUTH);
        } catch (Exception ex) {
            Toast.makeText(this, "Export failed: " + ex.getMessage(), Toast.LENGTH_LONG).show();
        }
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (resultCode != RESULT_OK || data == null || data.getData() == null) return;
        Uri uri = data.getData();

        if (requestCode == REQ_IMPORT_DOC) {
            try {
                String content = readUriText(uri);
                handleImportedText(content, "");
            } catch (Exception ex) {
                Toast.makeText(this, "Read failed: " + ex.getMessage(), Toast.LENGTH_LONG).show();
            }
        } else if (requestCode == REQ_EXPORT_AUTH) {
            try (OutputStream os = getContentResolver().openOutputStream(uri)) {
                if (os != null) os.write(pendingOnboardingJson.getBytes(StandardCharsets.UTF_8));
                Toast.makeText(this, "Saved Student .amuranauth file cleanly!", Toast.LENGTH_LONG).show();
            } catch (Exception ex) {
                Toast.makeText(this, "Save failed: " + ex.getMessage(), Toast.LENGTH_LONG).show();
            }
        }
    }

    private void handleImportedText(String content, String password) {
        String trimmed = content.trim();
        if (trimmed.contains("-----BEGIN") && trimmed.contains("PRIVATE KEY")) {
            try {
                AmuranCrypto.MasterBundle b = new AmuranCrypto.MasterBundle();
                b.keyName = "imported";
                b.privateKeyPem = trimmed;
                mgr.applyAndSaveBundle(b);
                Toast.makeText(this, "Imported Master .pem private key!", Toast.LENGTH_LONG).show();
                refreshAllUi();
            } catch (Exception ex) {
                Toast.makeText(this, "PEM import failed: " + ex.getMessage(), Toast.LENGTH_LONG).show();
            }
            return;
        }
        try {
            Map<String, Object> peek = MiniJson.parseObject(trimmed);
            if (!MiniJson.str(peek, "format").contains("master") && trimmed.contains("authorized_masters")
                    && MiniJson.str(peek, "private_key_pem").isEmpty()) {
                Toast.makeText(this,
                        "That looks like a Student .amuranauth file! On Android Master, import a .amuranmaster bundle exported from PC Configurator.",
                        Toast.LENGTH_LONG).show();
                return;
            }
            AmuranCrypto.MasterBundle b = AmuranCrypto.parseMasterBundle(trimmed, password);
            mgr.applyAndSaveBundle(b);
            if (relayUrlInput != null) relayUrlInput.setText(b.relayUrl);
            if (roomIdInput != null) roomIdInput.setText(b.roomId);
            if (roomSecretInput != null) roomSecretInput.setText(b.roomSecret);
            Toast.makeText(this, "Paired Android Master with key: " + b.keyName, Toast.LENGTH_LONG).show();
            refreshAllUi();
        } catch (AmuranCrypto.PasswordRequiredException req) {
            promptPasswordAndRetry(trimmed, "Enter Import Password for \"" + req.keyName + "\":");
        } catch (AmuranCrypto.WrongPasswordException wrong) {
            promptPasswordAndRetry(trimmed, "Incorrect password. Try again:");
        } catch (Exception ex) {
            Toast.makeText(this, "Import error: " + ex.getMessage(), Toast.LENGTH_LONG).show();
        }
    }

    private void promptPasswordAndRetry(String rawJson, String message) {
        EditText pwBox = new EditText(this);
        pwBox.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        pwBox.setHint("Import Password");
        new AlertDialog.Builder(this)
                .setTitle("Unlock AMURAN Master Bundle")
                .setMessage(message)
                .setView(pwBox)
                .setPositiveButton("Unlock", (d, w) -> handleImportedText(rawJson, pwBox.getText().toString()))
                .setNegativeButton("Cancel", null)
                .show();
    }

    private String readUriText(Uri uri) throws Exception {
        try (InputStream is = getContentResolver().openInputStream(uri);
             ByteArrayOutputStream baos = new ByteArrayOutputStream()) {
            if (is == null) throw new IllegalStateException("Unable to open selected document");
            byte[] buf = new byte[8192];
            int n;
            while ((n = is.read(buf)) >= 0) baos.write(buf, 0, n);
            return new String(baos.toByteArray(), StandardCharsets.UTF_8);
        }
    }

    @Override
    public void onRelayStatusChanged(boolean connected, String detail) {
        refreshHeaderBadges();
    }

    @Override
    public void onAgentsChanged() {
        refreshAgentsList();
        refreshHeaderBadges();
    }

    @Override
    public void onAgentFrameUpdated(String agentId) {
        refreshAgentsList();
    }

    @Override
    public void onError(String message) {
        if (message != null && !message.isEmpty()) {
            Toast.makeText(this, message, Toast.LENGTH_SHORT).show();
        }
    }
}
