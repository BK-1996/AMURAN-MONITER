package com.bk.amuran;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Intent;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.graphics.Typeface;
import android.net.Uri;
import android.os.Bundle;
import android.text.InputType;
import android.text.TextUtils;
import android.view.Gravity;
import android.view.View;
import android.view.WindowManager;
import android.widget.Button;
import android.widget.EditText;
import android.widget.FrameLayout;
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
import java.util.ArrayList;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * AMURAN Monitor v3.1 Android Console — Approved Sleek NOC & Cinema Design.
 * Matches the verified preview layout: compact header, clean telemetry strip,
 * edge-to-edge 16:9 Student cards with overlay pills & Watch/Stop pills,
 * floating bottom tab dock, and clean 3-card Key & Cross-ISP setup.
 */
public final class MainActivity extends Activity implements AmuranMasterClient.Observer {

    private static final int REQ_EXPORT_AUTH = 1002;
    private static final int REQ_IMPORT_DOC = 1001;

    private static final class TileHolder {
        LinearLayout card;
        ImageView thumb;
        TextView placeholderTv;
        TextView statusBadge;
        TextView titleTv;
        TextView metaTv;
        long lastDecodedAt;
    }

    private MasterSessionManager mgr;
    private TextView liveCountPill;
    private TextView telemetryKeyTv;
    private TextView telemetryNetTv;

    private LinearLayout pageMonitor;
    private LinearLayout pageKey;
    private Button navMonitorBtn;
    private Button navKeyBtn;

    private LinearLayout agentsHost;
    private LinearLayout emptyStateCard;
    private TextView emptyTitleTv;
    private TextView emptyBodyTv;
    private Button emptyActionBtn;

    private TextView identitySummaryView;
    private LinearLayout advancedOptionsWrap;
    private Button advancedToggleBtn;
    private EditText keyNameInput;
    private EditText locationInput;
    private EditText exportPwInput;
    private EditText relayUrlInput;
    private EditText directIpInput;
    private String pendingOnboardingJson = "";

    private final Map<String, TileHolder> tileMap = new LinkedHashMap<>();
    private final ExecutorService bgExec = Executors.newCachedThreadPool();
    private boolean autoScannedOnce = false;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        mgr = MasterSessionManager.get(this);

        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setBackgroundColor(AmuranUiKit.SURFACE);

        root.addView(buildHeader());

        ScrollView scroller = new ScrollView(this);
        scroller.setFillViewport(true);
        LinearLayout contentWrap = new LinearLayout(this);
        contentWrap.setOrientation(LinearLayout.VERTICAL);
        int pad = AmuranUiKit.dp(this, 12);
        contentWrap.setPadding(pad, AmuranUiKit.dp(this, 8), pad, pad);

        pageMonitor = buildMonitorPage();
        pageKey = buildKeyPage();

        contentWrap.addView(pageMonitor);
        contentWrap.addView(pageKey);
        scroller.addView(contentWrap);

        root.addView(scroller, new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f));
        root.addView(buildBottomDock());
        setContentView(root);

        switchTab(0);
        refreshAllUi();
    }

    @Override
    protected void onResume() {
        super.onResume();
        mgr.attachPermissionUi(this);
        mgr.addListener(this);
        refreshAllUi();
        if (!autoScannedOnce && mgr.getClient().getIdentity() != null) {
            autoScannedOnce = true;
            mgr.reconnectKnownLanHosts();
            runLanScan(true);
        }
    }

    @Override
    protected void onPause() {
        mgr.detachPermissionUi(this);
        mgr.removeListener(this);
        super.onPause();
    }

    @Override
    protected void onDestroy() {
        bgExec.shutdownNow();
        super.onDestroy();
    }

    private View buildHeader() {
        LinearLayout hdr = new LinearLayout(this);
        hdr.setOrientation(LinearLayout.VERTICAL);
        hdr.setBackground(AmuranUiKit.gradientBox(0xFF0C1913, 0xFF070E0B, 0, 0, this));

        LinearLayout topRow = new LinearLayout(this);
        topRow.setOrientation(LinearLayout.HORIZONTAL);
        topRow.setGravity(Gravity.CENTER_VERTICAL);
        int px = AmuranUiKit.dp(this, 14);
        int py = AmuranUiKit.dp(this, 11);
        topRow.setPadding(px, py, px, py);

        ImageView logo = new ImageView(this);
        logo.setImageResource(R.mipmap.ic_launcher);
        LinearLayout.LayoutParams logoLp = new LinearLayout.LayoutParams(
                AmuranUiKit.dp(this, 32), AmuranUiKit.dp(this, 32));
        logoLp.rightMargin = AmuranUiKit.dp(this, 10);
        topRow.addView(logo, logoLp);

        LinearLayout titleCol = new LinearLayout(this);
        titleCol.setOrientation(LinearLayout.VERTICAL);
        TextView appTitle = new TextView(this);
        appTitle.setText("AMURAN");
        appTitle.setTextColor(0xFFFFFFFF);
        appTitle.setTextSize(16);
        appTitle.setTypeface(Typeface.DEFAULT_BOLD);

        TextView subTitle = new TextView(this);
        subTitle.setText("Master · View Only");
        subTitle.setTextColor(0xFF34D399);
        subTitle.setTextSize(11);
        subTitle.setTypeface(Typeface.DEFAULT_BOLD);
        titleCol.addView(appTitle);
        titleCol.addView(subTitle);
        topRow.addView(titleCol, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));

        liveCountPill = AmuranUiKit.makeBadge(this, "0 Live", "ok");
        LinearLayout.LayoutParams lLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        lLp.rightMargin = AmuranUiKit.dp(this, 8);
        topRow.addView(liveCountPill, lLp);

        Button scanBtn = AmuranUiKit.makePillAction(this, "Scan", "primary", v -> runLanScan(false));
        topRow.addView(scanBtn);

        hdr.addView(topRow);
        View divider = new View(this);
        divider.setBackgroundColor(0xFF182B22);
        hdr.addView(divider, new LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 1));
        return hdr;
    }

    private LinearLayout buildMonitorPage() {
        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);

        // Compact 1-line Telemetry Strip (matches Preview)
        LinearLayout telemetry = new LinearLayout(this);
        telemetry.setOrientation(LinearLayout.HORIZONTAL);
        telemetry.setGravity(Gravity.CENTER_VERTICAL);
        LinearLayout.LayoutParams tLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        tLp.bottomMargin = AmuranUiKit.dp(this, 10);
        tLp.leftMargin = AmuranUiKit.dp(this, 2);
        tLp.rightMargin = AmuranUiKit.dp(this, 2);
        telemetry.setLayoutParams(tLp);

        telemetryKeyTv = new TextView(this);
        telemetryKeyTv.setText("Key: None");
        telemetryKeyTv.setTextColor(AmuranUiKit.MUTED);
        telemetryKeyTv.setTextSize(12);
        telemetry.addView(telemetryKeyTv, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));

        telemetryNetTv = new TextView(this);
        telemetryNetTv.setText("● Wi-Fi LAN");
        telemetryNetTv.setTextColor(0xFF34D399);
        telemetryNetTv.setTextSize(12);
        telemetryNetTv.setTypeface(Typeface.DEFAULT_BOLD);
        telemetry.addView(telemetryNetTv);
        page.addView(telemetry);

        // Sleek Hero Empty State with Nano Banana Art when waiting
        emptyStateCard = AmuranUiKit.makeCard(this);
        ImageView heroBanner = new ImageView(this);
        heroBanner.setImageResource(R.drawable.amuran_hero);
        heroBanner.setScaleType(ImageView.ScaleType.CENTER_CROP);
        LinearLayout.LayoutParams hbLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, AmuranUiKit.dp(this, 96));
        hbLp.bottomMargin = AmuranUiKit.dp(this, 10);
        emptyStateCard.addView(heroBanner, hbLp);

        emptyTitleTv = AmuranUiKit.makeSectionTitle(this, "Generate Your Master Key");
        emptyBodyTv = AmuranUiKit.makeMutedText(this, "", 12.5f);
        emptyActionBtn = AmuranUiKit.makeButton(this, "Setup Master Key & Password", true, v -> switchTab(1));
        LinearLayout.LayoutParams eaLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        eaLp.topMargin = AmuranUiKit.dp(this, 10);
        emptyStateCard.addView(emptyTitleTv);
        emptyStateCard.addView(emptyBodyTv);
        emptyStateCard.addView(emptyActionBtn, eaLp);
        page.addView(emptyStateCard);

        agentsHost = new LinearLayout(this);
        agentsHost.setOrientation(LinearLayout.VERTICAL);
        page.addView(agentsHost);
        return page;
    }

    private LinearLayout buildKeyPage() {
        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);

        // Card 1: Classroom Master Key & Required Password
        LinearLayout genCard = AmuranUiKit.makeCard(this);
        genCard.addView(AmuranUiKit.makeSectionTitle(this, "1. Classroom Key & Master Password"));

        LinearLayout nameLocRow = new LinearLayout(this);
        nameLocRow.setOrientation(LinearLayout.HORIZONTAL);
        keyNameInput = AmuranUiKit.makeInput(this, "Key name (e.g. classroom1)", "classroom1");
        locationInput = AmuranUiKit.makeInput(this, "Location (e.g. Lab-01)", "Lab-01");
        LinearLayout.LayoutParams knLp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        knLp.rightMargin = AmuranUiKit.dp(this, 8);
        knLp.bottomMargin = AmuranUiKit.dp(this, 8);
        LinearLayout.LayoutParams locLp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        locLp.bottomMargin = AmuranUiKit.dp(this, 8);
        nameLocRow.addView(keyNameInput, knLp);
        nameLocRow.addView(locationInput, locLp);
        genCard.addView(nameLocRow);

        exportPwInput = AmuranUiKit.makeInput(this, "Master Password (Required)", "");
        exportPwInput.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        genCard.addView(exportPwInput);

        TextView pwHint = AmuranUiKit.makeMutedText(this,
                "Required on Android Master: protects key file & allows Student PCs to verify uninstall if offline.",
                11.5f);
        LinearLayout.LayoutParams pwhLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        pwhLp.bottomMargin = AmuranUiKit.dp(this, 10);
        genCard.addView(pwHint, pwhLp);

        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.HORIZONTAL);
        Button genBtn = AmuranUiKit.makeButton(this, "Generate Key", true, v -> generateAndroidKey());
        Button expBtn = AmuranUiKit.makeButton(this, "Export .amuranauth", false, v -> exportOnboardingDoc());
        LinearLayout.LayoutParams lpA = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        lpA.rightMargin = AmuranUiKit.dp(this, 8);
        row.addView(genBtn, lpA);
        row.addView(expBtn, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        genCard.addView(row);

        identitySummaryView = AmuranUiKit.makeMutedText(this, "No Master Key generated yet.", 11.5f);
        LinearLayout.LayoutParams idLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        idLp.topMargin = AmuranUiKit.dp(this, 8);
        genCard.addView(identitySummaryView, idLp);
        page.addView(genCard);

        // Card 2: Connect Student PC (Wi-Fi / Tailscale / Cross-ISP)
        LinearLayout connCard = AmuranUiKit.makeCard(this);
        connCard.addView(AmuranUiKit.makeSectionTitle(this, "2. Connect Student PC"));

        LinearLayout ipRow = new LinearLayout(this);
        ipRow.setOrientation(LinearLayout.HORIZONTAL);
        ipRow.setGravity(Gravity.CENTER_VERTICAL);
        directIpInput = AmuranUiKit.makeInput(this, "Student Wi-Fi or Tailscale IP", "");
        LinearLayout.LayoutParams ipInLp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        ipInLp.rightMargin = AmuranUiKit.dp(this, 8);
        ipRow.addView(directIpInput, ipInLp);

        Button ipBtn = AmuranUiKit.makeButton(this, "Connect", true, v -> {
            String host = directIpInput.getText().toString().trim();
            if (host.isEmpty()) {
                Toast.makeText(this, "Enter Student Wi-Fi or Tailscale IP", Toast.LENGTH_SHORT).show();
                return;
            }
            AmuranMasterClient.AgentState existing = mgr.getClient().findAgentByIp(host);
            if (existing != null && existing.online && existing.e2eeActive) {
                Toast.makeText(this, "Already connected to " + (existing.hostname.isEmpty() ? host : existing.hostname), Toast.LENGTH_SHORT).show();
                openCinemaView(existing.id);
                return;
            }
            mgr.rememberLanHost(host);
            mgr.getClient().connectLanAgent("", host, 12100);
            Toast.makeText(this, "Connecting to " + host + "...", Toast.LENGTH_SHORT).show();
            switchTab(0);
        });
        ipRow.addView(ipBtn);
        connCard.addView(ipRow);

        advancedToggleBtn = AmuranUiKit.makeButton(this, "Cross-ISP Relay & Import Options", false, v -> {
            boolean show = advancedOptionsWrap.getVisibility() != View.VISIBLE;
            advancedOptionsWrap.setVisibility(show ? View.VISIBLE : View.GONE);
            advancedToggleBtn.setText(show ? "Hide Advanced Options" : "Cross-ISP Relay & Import Options");
        });
        LinearLayout.LayoutParams advBtnLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        advBtnLp.topMargin = AmuranUiKit.dp(this, 8);
        connCard.addView(advancedToggleBtn, advBtnLp);

        advancedOptionsWrap = new LinearLayout(this);
        advancedOptionsWrap.setOrientation(LinearLayout.VERTICAL);
        advancedOptionsWrap.setVisibility(View.GONE);
        LinearLayout.LayoutParams advWrapLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        advWrapLp.topMargin = AmuranUiKit.dp(this, 10);

        TextView relayHint = AmuranUiKit.makeMutedText(this,
                "Optional: paste PC Relay URL if Student is on a different internet (without Tailscale):", 11.5f);
        LinearLayout.LayoutParams rhLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        rhLp.bottomMargin = AmuranUiKit.dp(this, 6);
        advancedOptionsWrap.addView(relayHint, rhLp);

        relayUrlInput = AmuranUiKit.makeInput(this, "Relay URL (e.g. wss://...trycloudflare.com)", "");
        advancedOptionsWrap.addView(relayUrlInput);

        LinearLayout advBtns = new LinearLayout(this);
        advBtns.setOrientation(LinearLayout.HORIZONTAL);
        Button saveRelayBtn = AmuranUiKit.makeButton(this, "Save Relay", true, v -> saveRelayAndConnect());
        Button impBtn = AmuranUiKit.makeButton(this, "Import Key", false, v -> pickKeyDocument());
        LinearLayout.LayoutParams lpB = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        lpB.rightMargin = AmuranUiKit.dp(this, 8);
        advBtns.addView(saveRelayBtn, lpB);
        advBtns.addView(impBtn, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        advancedOptionsWrap.addView(advBtns);
        connCard.addView(advancedOptionsWrap, advWrapLp);

        page.addView(connCard);

        TextView aboutTv = AmuranUiKit.makeMutedText(this,
                "AMURAN Monitor v3.1 · By BK · Reference: Veyon (GPLv2)",
                11);
        aboutTv.setGravity(Gravity.CENTER_HORIZONTAL);
        LinearLayout.LayoutParams abLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        abLp.topMargin = AmuranUiKit.dp(this, 4);
        abLp.bottomMargin = AmuranUiKit.dp(this, 8);
        page.addView(aboutTv, abLp);

        return page;
    }

    private View buildBottomDock() {
        LinearLayout outer = new LinearLayout(this);
        outer.setBackgroundColor(AmuranUiKit.SURFACE);
        int pad = AmuranUiKit.dp(this, 10);
        outer.setPadding(pad, AmuranUiKit.dp(this, 4), pad, pad);

        LinearLayout pillDock = new LinearLayout(this);
        pillDock.setOrientation(LinearLayout.HORIZONTAL);
        pillDock.setBackground(AmuranUiKit.boxBg(AmuranUiKit.PANEL, 0xFF1B2F25, 16, this));
        int ip = AmuranUiKit.dp(this, 6);
        pillDock.setPadding(ip, ip, ip, ip);

        navMonitorBtn = AmuranUiKit.makeButton(this, "Monitors", true, v -> switchTab(0));
        navKeyBtn = AmuranUiKit.makeButton(this, "Setup & Key", false, v -> switchTab(1));

        LinearLayout.LayoutParams lp1 = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        lp1.rightMargin = AmuranUiKit.dp(this, 6);
        pillDock.addView(navMonitorBtn, lp1);
        pillDock.addView(navKeyBtn, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        outer.addView(pillDock, new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT));
        return outer;
    }

    private void switchTab(int idx) {
        pageMonitor.setVisibility(idx == 0 ? View.VISIBLE : View.GONE);
        pageKey.setVisibility(idx == 1 ? View.VISIBLE : View.GONE);
        styleNavBtn(navMonitorBtn, idx == 0);
        styleNavBtn(navKeyBtn, idx == 1);
    }

    private void styleNavBtn(Button b, boolean active) {
        b.setTextColor(active ? 0xFF03150D : 0xFF89B09C);
        b.setBackground(active
                ? AmuranUiKit.boxBg(AmuranUiKit.ACCENT, AmuranUiKit.ACCENT, 12, this)
                : AmuranUiKit.boxBg(0x00000000, 0, 12, this));
    }

    private void refreshAllUi() {
        refreshHeaderBadges();
        refreshIdentityCard();
        syncAgentTiles();
    }

    private void refreshHeaderBadges() {
        AmuranMasterClient cl = mgr.getClient();
        AmuranCrypto.MasterBundle id = cl.getIdentity();
        telemetryKeyTv.setText("Key: " + ((id != null && !id.keyName.isEmpty()) ? id.keyName : "None"));
        telemetryKeyTv.setTextColor((id != null && !id.keyName.isEmpty()) ? 0xFF34D399 : AmuranUiKit.WARN);

        if (cl.isRelayConnected()) {
            telemetryNetTv.setText("● Cross-ISP Relay");
            telemetryNetTv.setTextColor(0xFF34D399);
        } else if (cl.getRelayUrl().isEmpty()) {
            telemetryNetTv.setText("● Wi-Fi LAN Ready");
            telemetryNetTv.setTextColor(0xFF34D399);
        } else {
            telemetryNetTv.setText("● Connecting Relay...");
            telemetryNetTv.setTextColor(AmuranUiKit.WARN);
        }

        int onCount = 0;
        for (AmuranMasterClient.AgentState st : cl.getAgentsSnapshot()) {
            if (st.online) onCount++;
        }
        liveCountPill.setText(onCount + " Live");
        AmuranUiKit.styleBadge(this, liveCountPill, onCount > 0 ? "ok" : "neutral");
    }

    private void refreshIdentityCard() {
        AmuranCrypto.MasterBundle id = mgr.getClient().getIdentity();
        if (id == null || id.privateKeyPem.isEmpty()) {
            identitySummaryView.setText("No Master Key yet. Tap Generate Key, then Export .amuranauth for Students.");
            return;
        }
        if (keyNameInput != null && !id.keyName.isEmpty() && ("classroom1".equals(keyNameInput.getText().toString().trim()) || keyNameInput.getText().toString().trim().isEmpty())) {
            keyNameInput.setText(id.keyName);
        }
        if (locationInput != null && !id.location.isEmpty() && ("Lab-01".equals(locationInput.getText().toString().trim()) || locationInput.getText().toString().trim().isEmpty())) {
            locationInput.setText(id.location);
        }
        if (relayUrlInput.getText().toString().isEmpty() && !mgr.getClient().getRelayUrl().isEmpty()) {
            relayUrlInput.setText(mgr.getClient().getRelayUrl());
        }
        String shortFp = id.fingerprint.length() > 14 ? id.fingerprint.substring(0, 14) + "..." : id.fingerprint;
        identitySummaryView.setText("Active & Saved: " + id.keyName + " (RSA-4096) · ID " + shortFp + "\nEnrolled students keep monitoring automatically — tap Export .amuranauth for more PCs.");
    }

    /**
     * Updates existing Student cards in-place without destroying the view tree (prevents flicker and lag).
     */
    private void syncAgentTiles() {
        List<AmuranMasterClient.AgentState> list = mgr.getClient().getAgentsSnapshot();
        Set<String> activeIds = new HashSet<>();
        for (AmuranMasterClient.AgentState st : list) {
            activeIds.add(st.id);
        }
        for (String oldId : new ArrayList<>(tileMap.keySet())) {
            if (!activeIds.contains(oldId)) {
                TileHolder removed = tileMap.remove(oldId);
                if (removed != null) agentsHost.removeView(removed.card);
            }
        }
        if (list.isEmpty()) {
            emptyStateCard.setVisibility(View.VISIBLE);
            boolean hasKey = mgr.getClient().getIdentity() != null;
            emptyTitleTv.setText(hasKey ? "Waiting for Student PCs" : "Generate Your Master Key");
            emptyBodyTv.setText(hasKey
                    ? "Import " + mgr.getClient().getIdentity().keyName + ".amuranauth on each Student PC (only once — it stays connected automatically)."
                    : "Open Setup & Key -> enter Master Password -> tap Generate Key -> tap Export .amuranauth -> import on Student PC.");
            emptyActionBtn.setVisibility(hasKey ? View.GONE : View.VISIBLE);
            return;
        }
        emptyStateCard.setVisibility(View.GONE);

        for (AmuranMasterClient.AgentState st : list) {
            TileHolder th = tileMap.get(st.id);
            if (th == null) {
                th = createTileHolder(st);
                tileMap.put(st.id, th);
                agentsHost.addView(th.card);
            }
            updateTileHolderMetadata(th, st);
        }
    }

    private TileHolder createTileHolder(AmuranMasterClient.AgentState st) {
        TileHolder th = new TileHolder();
        th.card = new LinearLayout(this);
        th.card.setOrientation(LinearLayout.VERTICAL);
        th.card.setBackground(AmuranUiKit.boxBg(AmuranUiKit.PANEL2, AmuranUiKit.BORDER, 16, this));
        th.card.setElevation(AmuranUiKit.dp(this, 5));
        LinearLayout.LayoutParams cardLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        cardLp.bottomMargin = AmuranUiKit.dp(this, 12);
        th.card.setLayoutParams(cardLp);

        // Clean edge-to-edge 16:9 Screen Preview (zero floating dark overlays over thumbnail)
        final String agentId = st.id;
        FrameLayout screenWrap = new FrameLayout(this);
        screenWrap.setBackgroundColor(0xFF040806);
        int widthPx = getResources().getDisplayMetrics().widthPixels - AmuranUiKit.dp(this, 26);
        int h169 = Math.max(AmuranUiKit.dp(this, 185), Math.round(widthPx * 9f / 16f));
        screenWrap.setOnClickListener(v -> openCinemaView(agentId));

        th.thumb = new ImageView(this);
        th.thumb.setScaleType(ImageView.ScaleType.FIT_CENTER);
        screenWrap.addView(th.thumb, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));

        th.placeholderTv = new TextView(this);
        th.placeholderTv.setText("Connecting encrypted stream...");
        th.placeholderTv.setTextColor(AmuranUiKit.MUTED);
        th.placeholderTv.setTextSize(12);
        th.placeholderTv.setGravity(Gravity.CENTER);
        screenWrap.addView(th.placeholderTv, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));

        th.card.addView(screenWrap, new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, h169));

        // Clean solid footer: Title + Status Badge on top row, Meta info below, Watch / Stop / Remove pills
        LinearLayout foot = new LinearLayout(this);
        foot.setOrientation(LinearLayout.VERTICAL);
        foot.setPadding(AmuranUiKit.dp(this, 14), AmuranUiKit.dp(this, 10), AmuranUiKit.dp(this, 14), AmuranUiKit.dp(this, 11));

        LinearLayout titleRow = new LinearLayout(this);
        titleRow.setOrientation(LinearLayout.HORIZONTAL);
        titleRow.setGravity(Gravity.CENTER_VERTICAL);

        th.titleTv = new TextView(this);
        th.titleTv.setTextColor(0xFFFFFFFF);
        th.titleTv.setTextSize(14);
        th.titleTv.setTypeface(Typeface.DEFAULT_BOLD);
        th.titleTv.setSingleLine(true);
        th.titleTv.setEllipsize(TextUtils.TruncateAt.END);
        titleRow.addView(th.titleTv, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));

        th.statusBadge = AmuranUiKit.makeBadge(this, "LIVE", "ok");
        titleRow.addView(th.statusBadge);

        th.metaTv = AmuranUiKit.makeMutedText(this, "", 11.5f);
        foot.addView(titleRow);
        foot.addView(th.metaTv);

        LinearLayout actionRow = new LinearLayout(this);
        actionRow.setOrientation(LinearLayout.HORIZONTAL);
        actionRow.setGravity(Gravity.CENTER_VERTICAL);
        LinearLayout.LayoutParams arLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        arLp.topMargin = AmuranUiKit.dp(this, 8);

        Button watchBtn = AmuranUiKit.makePillAction(this, "Watch", "primary", v -> openCinemaView(agentId));
        LinearLayout.LayoutParams wLp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        wLp.rightMargin = AmuranUiKit.dp(this, 6);
        actionRow.addView(watchBtn, wLp);

        Button stopBtn = AmuranUiKit.makePillAction(this, "Stop", "danger", v -> confirmStopStudent(agentId));
        LinearLayout.LayoutParams sLp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        sLp.rightMargin = AmuranUiKit.dp(this, 6);
        actionRow.addView(stopBtn, sLp);

        Button remBtn = AmuranUiKit.makePillAction(this, "Remove", "normal", v -> confirmRemoveStudent(agentId));
        actionRow.addView(remBtn, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        foot.addView(actionRow, arLp);

        th.card.addView(foot);
        return th;
    }

    private void openCinemaView(String agentId) {
        AmuranMasterClient.AgentState st = mgr.getClient().getAgent(agentId);
        Intent it = new Intent(MainActivity.this, RemoteViewActivity.class);
        it.addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_CLEAR_TOP);
        it.putExtra(RemoteViewActivity.EXTRA_AGENT_ID, agentId);
        if (st != null) {
            String hostIp = !st.localIp.isEmpty() ? st.localIp : st.tailscaleIp;
            it.putExtra(RemoteViewActivity.EXTRA_HOST_IP, hostIp);
        }
        startActivity(it);
    }

    private void updateTileHolderMetadata(TileHolder th, AmuranMasterClient.AgentState st) {
        th.titleTv.setText((st.hostname.isEmpty() ? st.id : st.hostname) + " · " + st.username);
        String net = st.connectionMode.toUpperCase();
        String ipShown = !st.localIp.isEmpty() ? st.localIp : (!st.tailscaleIp.isEmpty() ? st.tailscaleIp : "");
        String ipSuffix = ipShown.isEmpty() ? "" : (" · " + ipShown);

        if (st.monitoringPaused) {
            th.statusBadge.setText("PAUSED");
            AmuranUiKit.styleBadge(this, th.statusBadge, "warn");
            th.metaTv.setText("Paused by Student (Both Mode)" + ipSuffix);
            th.metaTv.setTextColor(AmuranUiKit.WARN);
            th.thumb.setImageDrawable(null);
            th.placeholderTv.setText("Screen Sharing Paused (Both Mode)");
            th.placeholderTv.setVisibility(View.VISIBLE);
        } else if (!st.online) {
            th.statusBadge.setText("RECONNECTING");
            AmuranUiKit.styleBadge(this, th.statusBadge, "warn");
            th.metaTv.setText(st.location + " · Offline" + ipSuffix);
            th.metaTv.setTextColor(AmuranUiKit.MUTED);
        } else {
            boolean oldVer = !st.appVersion.isEmpty() && AmuranMasterClient.isLegacyVersionBelow21(st.appVersion);
            th.statusBadge.setText(oldVer ? "UPDATE <2.1" : (st.e2eeActive ? "LIVE" : "PAIRING"));
            AmuranUiKit.styleBadge(this, th.statusBadge, oldVer ? "warn" : (st.e2eeActive ? "ok" : "neutral"));
            th.metaTv.setText(st.location + " · " + net + ipSuffix);
            th.metaTv.setTextColor(AmuranUiKit.MUTED);
            if (st.latestJpeg == null || st.latestJpeg.length == 0) {
                th.placeholderTv.setText("Awaiting encrypted stream...");
                th.placeholderTv.setVisibility(View.VISIBLE);
            }
        }
    }

    private void updateTileFrameOnly(String agentId) {
        AmuranMasterClient.AgentState st = mgr.getClient().getAgent(agentId);
        if (st == null) return;
        TileHolder th = tileMap.get(agentId);
        if (th == null) {
            syncAgentTiles();
            th = tileMap.get(agentId);
            if (th == null) return;
        }
        if (st.monitoringPaused || st.latestJpeg == null || st.latestJpeg.length == 0) return;

        long now = System.currentTimeMillis();
        if (now - th.lastDecodedAt < 180) return;
        th.lastDecodedAt = now;

        final byte[] jpeg = st.latestJpeg;
        final TileHolder target = th;
        bgExec.execute(() -> {
            BitmapFactory.Options opts = new BitmapFactory.Options();
            opts.inSampleSize = 2;
            opts.inPreferredConfig = Bitmap.Config.RGB_565;
            Bitmap bmp = BitmapFactory.decodeByteArray(jpeg, 0, jpeg.length, opts);
            if (bmp != null) {
                runOnUiThread(() -> {
                    target.thumb.setImageBitmap(bmp);
                    target.placeholderTv.setVisibility(View.GONE);
                });
            }
        });
    }

    private void confirmStopStudent(final String agentId) {
        AmuranMasterClient.AgentState st = mgr.getClient().getAgent(agentId);
        String label = (st != null && !st.hostname.isEmpty()) ? st.hostname : agentId;
        new AlertDialog.Builder(this)
                .setTitle("Stop Student Monitoring")
                .setMessage("Stop background monitoring service on " + label + "?\n\nIt will remain stopped until restarted on that PC.")
                .setPositiveButton("Stop Student", (d, w) -> {
                    mgr.getClient().stopStudentAgent(agentId);
                    Toast.makeText(this, "Sent E2EE stop command to " + label, Toast.LENGTH_SHORT).show();
                })
                .setNegativeButton("Cancel", null)
                .show();
    }

    private void confirmRemoveStudent(final String agentId) {
        AmuranMasterClient.AgentState st = mgr.getClient().getAgent(agentId);
        String label = (st != null && !st.hostname.isEmpty()) ? st.hostname : agentId;
        String ip = st != null ? st.localIp : "";
        new AlertDialog.Builder(this)
                .setTitle("Remove " + label)
                .setMessage("Remove this Student PC from AMURAN Monitor?\n\n• Remove: hides/disconnects from this app.\n• Unpair & Remove: also unpairs this Master key from the Student PC.")
                .setPositiveButton("Remove", (d, w) -> {
                    mgr.forgetLanHost(ip);
                    mgr.getClient().removeStudent(agentId, false);
                    syncAgentTiles();
                    refreshHeaderBadges();
                    Toast.makeText(this, "Removed " + label, Toast.LENGTH_SHORT).show();
                })
                .setNeutralButton("Unpair & Remove", (d, w) -> {
                    mgr.forgetLanHost(ip);
                    mgr.getClient().removeStudent(agentId, true);
                    syncAgentTiles();
                    refreshHeaderBadges();
                    Toast.makeText(this, "Unpaired and removed " + label, Toast.LENGTH_SHORT).show();
                })
                .setNegativeButton("Cancel", null)
                .show();
    }

    private void saveRelayAndConnect() {
        String rUrl = relayUrlInput.getText().toString().trim();
        AmuranCrypto.MasterBundle id = mgr.getClient().getIdentity();
        String roomId = id != null ? id.roomId : "";
        String roomSecret = id != null ? id.roomSecret : "";
        mgr.saveTransportSettings(rUrl, roomId, roomSecret);
        Toast.makeText(this, rUrl.isEmpty() ? "Switched to Wi-Fi LAN mode" : "Connecting to Cross-ISP Relay...", Toast.LENGTH_SHORT).show();
        refreshHeaderBadges();
    }

    private void runLanScan(final boolean silent) {
        if (!silent) {
            Toast.makeText(this, "Scanning class Wi-Fi...", Toast.LENGTH_SHORT).show();
        }
        bgExec.execute(() -> {
            List<Map<String, Object>> found = mgr.getClient().scanLanAgentsSync();
            runOnUiThread(() -> {
                if (!silent) {
                    Toast.makeText(this, "Found " + found.size() + " Student PC(s)", Toast.LENGTH_SHORT).show();
                }
                syncAgentTiles();
            });
        });
    }

    private boolean requireMasterPassword() {
        String pw = exportPwInput != null ? exportPwInput.getText().toString().trim() : "";
        if (pw.isEmpty()) {
            if (exportPwInput != null) {
                exportPwInput.setError("Master Password is required on Android");
                exportPwInput.requestFocus();
            }
            Toast.makeText(this, "Enter a Master Password first (required on Android Master)", Toast.LENGTH_LONG).show();
            return false;
        }
        if (exportPwInput != null) exportPwInput.setError(null);
        return true;
    }

    private void generateAndroidKey() {
        if (!requireMasterPassword()) return;
        AmuranCrypto.MasterBundle existing = mgr.getClient().getIdentity();
        if (existing != null && !existing.privateKeyPem.isEmpty()) {
            new AlertDialog.Builder(this)
                    .setTitle("Master Key Already Active")
                    .setMessage("Key \"" + existing.keyName + "\" is already saved.\n\nAlready-enrolled Student PCs will continue connecting without regenerating. Only replace if you want a brand new key.")
                    .setPositiveButton("Use Export Instead", (d, w) -> exportOnboardingDoc())
                    .setNeutralButton("Generate New Key", (d, w) -> performGenerateAndroidKey())
                    .setNegativeButton("Cancel", null)
                    .show();
            return;
        }
        performGenerateAndroidKey();
    }

    private void performGenerateAndroidKey() {
        if (!requireMasterPassword()) return;
        String keyName = keyNameInput.getText().toString().trim();
        String loc = locationInput.getText().toString().trim();
        String rUrl = relayUrlInput.getText().toString().trim();
        if (keyName.isEmpty()) keyName = "classroom1";
        final String finalKeyName = keyName;
        Toast.makeText(this, "Generating RSA-4096 Master Key...", Toast.LENGTH_SHORT).show();
        bgExec.execute(() -> {
            try {
                AmuranCrypto.MasterBundle b = AmuranCrypto.generateNewMasterIdentity(finalKeyName, loc);
                b.relayUrl = rUrl;
                mgr.applyAndSaveBundle(b);
                runOnUiThread(() -> {
                    Toast.makeText(this, "Generated Master Key: " + b.keyName + ". Tap Export .amuranauth.", Toast.LENGTH_LONG).show();
                    refreshAllUi();
                });
            } catch (Exception ex) {
                runOnUiThread(() -> Toast.makeText(this, "Keygen failed: " + ex.getMessage(), Toast.LENGTH_LONG).show());
            }
        });
    }

    private void exportOnboardingDoc() {
        if (!requireMasterPassword()) return;
        AmuranCrypto.MasterBundle id = mgr.getClient().getIdentity();
        if (id == null || id.privateKeyPem.isEmpty()) {
            Toast.makeText(this, "Tap Generate Key first", Toast.LENGTH_SHORT).show();
            return;
        }
        String rUrl = relayUrlInput.getText().toString().trim();
        if (!rUrl.equals(mgr.getClient().getRelayUrl())) {
            mgr.saveTransportSettings(rUrl, id.roomId, id.roomSecret);
        }
        try {
            pendingOnboardingJson = AmuranCrypto.createStudentOnboardingJson(
                    id, rUrl, exportPwInput.getText().toString().trim());
            Intent it = new Intent(Intent.ACTION_CREATE_DOCUMENT);
            it.addCategory(Intent.CATEGORY_OPENABLE);
            it.setType("application/octet-stream");
            it.putExtra(Intent.EXTRA_TITLE, id.keyName + ".amuranauth");
            startActivityForResult(it, REQ_EXPORT_AUTH);
        } catch (Exception ex) {
            Toast.makeText(this, "Export failed: " + ex.getMessage(), Toast.LENGTH_LONG).show();
        }
    }

    private void pickKeyDocument() {
        Intent it = new Intent(Intent.ACTION_OPEN_DOCUMENT);
        it.addCategory(Intent.CATEGORY_OPENABLE);
        it.setType("*/*");
        startActivityForResult(it, REQ_IMPORT_DOC);
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (resultCode != RESULT_OK || data == null || data.getData() == null) return;
        Uri uri = data.getData();

        if (requestCode == REQ_EXPORT_AUTH) {
            try (OutputStream os = getContentResolver().openOutputStream(uri)) {
                if (os != null) os.write(pendingOnboardingJson.getBytes(StandardCharsets.UTF_8));
                Toast.makeText(this, "Saved .amuranauth key! Import it on Student PCs.", Toast.LENGTH_LONG).show();
            } catch (Exception ex) {
                Toast.makeText(this, "Save failed: " + ex.getMessage(), Toast.LENGTH_LONG).show();
            }
        } else if (requestCode == REQ_IMPORT_DOC) {
            try {
                handleImportedText(readUriText(uri), "");
            } catch (Exception ex) {
                Toast.makeText(this, "Read failed: " + ex.getMessage(), Toast.LENGTH_LONG).show();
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
                Toast.makeText(this, "Imported Master .pem key!", Toast.LENGTH_LONG).show();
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
                Toast.makeText(this, "That is a Student .amuranauth file. Use Generate Key -> Export .amuranauth here.", Toast.LENGTH_LONG).show();
                return;
            }
            AmuranCrypto.MasterBundle b = AmuranCrypto.parseMasterBundle(trimmed, password);
            mgr.applyAndSaveBundle(b);
            if (relayUrlInput != null) relayUrlInput.setText(b.relayUrl);
            Toast.makeText(this, "Imported Master Key: " + b.keyName, Toast.LENGTH_LONG).show();
            refreshAllUi();
        } catch (AmuranCrypto.PasswordRequiredException req) {
            promptPasswordAndRetry(trimmed, "Enter password for \"" + req.keyName + "\":");
        } catch (AmuranCrypto.WrongPasswordException wrong) {
            promptPasswordAndRetry(trimmed, "Incorrect password. Try again:");
        } catch (Exception ex) {
            Toast.makeText(this, "Import error: " + ex.getMessage(), Toast.LENGTH_LONG).show();
        }
    }

    private void promptPasswordAndRetry(String rawJson, String message) {
        EditText pwBox = new EditText(this);
        pwBox.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        pwBox.setHint("Password");
        new AlertDialog.Builder(this)
                .setTitle("Unlock Master Key")
                .setMessage(message)
                .setView(pwBox)
                .setPositiveButton("Unlock", (d, w) -> handleImportedText(rawJson, pwBox.getText().toString()))
                .setNegativeButton("Cancel", null)
                .show();
    }

    private String readUriText(Uri uri) throws Exception {
        try (InputStream is = getContentResolver().openInputStream(uri);
             ByteArrayOutputStream baos = new ByteArrayOutputStream()) {
            if (is == null) throw new IllegalStateException("Unable to open document");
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
        syncAgentTiles();
        refreshHeaderBadges();
    }

    @Override
    public void onAgentFrameUpdated(String agentId) {
        updateTileFrameOnly(agentId);
    }

    @Override
    public void onError(String message) {
        if (message != null && !message.isEmpty()) {
            Toast.makeText(this, message, Toast.LENGTH_SHORT).show();
        }
    }
}
