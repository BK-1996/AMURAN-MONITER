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
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * AMURAN Monitor v3.1 Android Console — Simple Master Role Only (View-Only).
 *  - Cyber-Emerald NOC Dashboard with live in-place thumbnail updates (zero stutter/flash).
 *  - Generates RSA-4096 Master Key and exports .amuranauth cleanly for Student PCs.
 *  - Cross-ISP Relay support (Cloudflare Tunnel wss:// or Tailscale ws://) + Class Wi-Fi LAN scan.
 */
public final class MainActivity extends Activity implements AmuranMasterClient.Observer {

    private static final int REQ_EXPORT_AUTH = 1002;
    private static final int REQ_IMPORT_DOC = 1001;

    private static final class TileHolder {
        LinearLayout card;
        ImageView thumb;
        TextView placeholderTv;
        TextView titleTv;
        TextView metaTv;
        TextView onlinePill;
        TextView e2eePill;
        long lastDecodedAt;
    }

    private MasterSessionManager mgr;
    private TextView statusBadge;
    private TextView keyBadge;
    private TextView onlineCountTv;
    private TextView e2eeCountTv;
    private TextView modeCountTv;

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
    private TextView relayTestStatusView;
    private EditText keyNameInput;
    private EditText locationInput;
    private EditText exportPwInput;
    private EditText relayUrlInput;
    private EditText directIpInput;
    private String pendingOnboardingJson = "";

    private final Map<String, TileHolder> tileMap = new LinkedHashMap<>();
    private final ExecutorService bgExec = Executors.newCachedThreadPool();

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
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
        pageKey = buildKeyPage();

        contentWrap.addView(pageMonitor);
        contentWrap.addView(pageKey);
        scroller.addView(contentWrap);

        root.addView(scroller, new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f));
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

    @Override
    protected void onDestroy() {
        bgExec.shutdownNow();
        super.onDestroy();
    }

    private View buildHeader() {
        LinearLayout hdr = new LinearLayout(this);
        hdr.setOrientation(LinearLayout.VERTICAL);
        hdr.setBackground(AmuranUiKit.gradientBox(0xFF0E1B14, 0xFF070D0A, 0, 0, this));
        int p = AmuranUiKit.dp(this, 12);
        hdr.setPadding(p, p, p, AmuranUiKit.dp(this, 10));

        LinearLayout topRow = new LinearLayout(this);
        topRow.setOrientation(LinearLayout.HORIZONTAL);
        topRow.setGravity(Gravity.CENTER_VERTICAL);

        ImageView logo = new ImageView(this);
        logo.setImageResource(R.mipmap.ic_launcher);
        LinearLayout.LayoutParams logoLp = new LinearLayout.LayoutParams(
                AmuranUiKit.dp(this, 36), AmuranUiKit.dp(this, 36));
        logoLp.rightMargin = AmuranUiKit.dp(this, 10);
        topRow.addView(logo, logoLp);

        LinearLayout titleCol = new LinearLayout(this);
        titleCol.setOrientation(LinearLayout.VERTICAL);
        TextView appTitle = new TextView(this);
        appTitle.setText("AMURAN Monitor");
        appTitle.setTextColor(AmuranUiKit.TEXT);
        appTitle.setTextSize(17.5f);
        appTitle.setTypeface(Typeface.DEFAULT_BOLD);

        TextView subTitle = new TextView(this);
        subTitle.setText("MASTER · VIEW-ONLY · BY BK");
        subTitle.setTextColor(0xFF34D399);
        subTitle.setTextSize(10.5f);
        subTitle.setTypeface(Typeface.DEFAULT_BOLD);
        titleCol.addView(appTitle);
        titleCol.addView(subTitle);
        topRow.addView(titleCol, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));

        keyBadge = AmuranUiKit.makeBadge(this, "No Key", "warn");
        LinearLayout.LayoutParams kLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        kLp.rightMargin = AmuranUiKit.dp(this, 6);
        topRow.addView(keyBadge, kLp);

        statusBadge = AmuranUiKit.makeBadge(this, "LAN Ready", "neutral");
        topRow.addView(statusBadge);
        hdr.addView(topRow);

        View divider = new View(this);
        divider.setBackgroundColor(AmuranUiKit.BORDER);
        LinearLayout.LayoutParams dLp = new LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 2);
        dLp.topMargin = AmuranUiKit.dp(this, 8);
        hdr.addView(divider, dLp);
        return hdr;
    }

    private LinearLayout buildMonitorPage() {
        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);

        // Hero stats + Nano Banana cyber banner + quick actions
        LinearLayout hero = AmuranUiKit.makeHeroCard(this);
        ImageView heroBanner = new ImageView(this);
        heroBanner.setImageResource(R.drawable.amuran_hero);
        heroBanner.setScaleType(ImageView.ScaleType.CENTER_CROP);
        LinearLayout.LayoutParams hbLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, AmuranUiKit.dp(this, 88));
        hbLp.bottomMargin = AmuranUiKit.dp(this, 10);
        hero.addView(heroBanner, hbLp);

        LinearLayout statsRow = new LinearLayout(this);
        statsRow.setOrientation(LinearLayout.HORIZONTAL);
        LinearLayout.LayoutParams srLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        srLp.bottomMargin = AmuranUiKit.dp(this, 10);
        statsRow.setLayoutParams(srLp);

        onlineCountTv = addStatBox(statsRow, "ONLINE", "0");
        e2eeCountTv = addStatBox(statsRow, "E2EE ACTIVE", "0");
        modeCountTv = addStatBox(statsRow, "NETWORK", "LAN");
        hero.addView(statsRow);

        LinearLayout actRow = new LinearLayout(this);
        actRow.setOrientation(LinearLayout.HORIZONTAL);
        Button scanBtn = AmuranUiKit.makeButton(this, "Scan Class Wi-Fi", true, v -> runLanScan());
        Button wakeBtn = AmuranUiKit.makeButton(this, "Refresh Screens", false, v -> {
            for (AmuranMasterClient.AgentState st : mgr.getClient().getAgentsSnapshot()) {
                if (st.online && st.e2eeActive && !st.monitoringPaused) {
                    mgr.getClient().requestScreenshot(st.id);
                }
            }
            Toast.makeText(this, "Refreshing student screens...", Toast.LENGTH_SHORT).show();
        });
        LinearLayout.LayoutParams lp1 = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        lp1.rightMargin = AmuranUiKit.dp(this, 8);
        actRow.addView(scanBtn, lp1);
        actRow.addView(wakeBtn, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        hero.addView(actRow);
        page.addView(hero);

        emptyStateCard = AmuranUiKit.makeCard(this);
        emptyTitleTv = AmuranUiKit.makeSectionTitle(this, "Step 1: Generate Your Master Key");
        emptyBodyTv = AmuranUiKit.makeMutedText(this, "", 12.5f);
        emptyActionBtn = AmuranUiKit.makeButton(this, "Open Student Key Setup", true, v -> switchTab(1));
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

    private TextView addStatBox(LinearLayout parent, String label, String initial) {
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        box.setGravity(Gravity.CENTER);
        box.setBackground(AmuranUiKit.boxBg(0xFF07100C, AmuranUiKit.BORDER, 9, this));
        int p = AmuranUiKit.dp(this, 8);
        box.setPadding(p, p, p, p);

        TextView val = new TextView(this);
        val.setText(initial);
        val.setTextColor(0xFF34D399);
        val.setTextSize(16);
        val.setTypeface(Typeface.DEFAULT_BOLD);

        TextView lbl = new TextView(this);
        lbl.setText(label);
        lbl.setTextColor(AmuranUiKit.MUTED);
        lbl.setTextSize(10);
        lbl.setTypeface(Typeface.DEFAULT_BOLD);

        box.addView(val);
        box.addView(lbl);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        lp.rightMargin = AmuranUiKit.dp(this, 6);
        parent.addView(box, lp);
        return val;
    }

    private LinearLayout buildKeyPage() {
        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);

        // Card 1: Generate Master Key & Export .amuranauth for Student PC
        LinearLayout genCard = AmuranUiKit.makeHeroCard(this);
        genCard.addView(AmuranUiKit.makeSectionTitle(this, "1. Generate Key & Export for Student PC"));
        genCard.addView(AmuranUiKit.makeMutedText(this,
                "Generate an RSA-4096 Master Key on Android, then tap Export Student Key to save classroom1.amuranauth and import it on Student PCs.", 12));

        keyNameInput = AmuranUiKit.makeInput(this, "Key name (e.g. classroom1)", "classroom1");
        locationInput = AmuranUiKit.makeInput(this, "Classroom / Location", "Lab-01");
        exportPwInput = AmuranUiKit.makeInput(this, "Student import password (optional)", "");
        exportPwInput.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);

        genCard.addView(keyNameInput);
        genCard.addView(locationInput);
        genCard.addView(exportPwInput);

        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.HORIZONTAL);
        Button genBtn = AmuranUiKit.makeButton(this, "Generate Key", true, v -> generateAndroidKey());
        Button expBtn = AmuranUiKit.makeButton(this, "Export Student Key", false, v -> exportOnboardingDoc());
        LinearLayout.LayoutParams lpA = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        lpA.rightMargin = AmuranUiKit.dp(this, 8);
        row.addView(genBtn, lpA);
        row.addView(expBtn, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        genCard.addView(row);

        identitySummaryView = AmuranUiKit.makeMutedText(this, "No Master Key generated yet.", 12);
        LinearLayout.LayoutParams idLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        idLp.topMargin = AmuranUiKit.dp(this, 10);
        genCard.addView(identitySummaryView, idLp);
        page.addView(genCard);

        // Card 2: Different Network / Cross-ISP Connection
        LinearLayout ispCard = AmuranUiKit.makeCard(this);
        ispCard.addView(AmuranUiKit.makeSectionTitle(this, "2. Different Network / Cross-ISP Setup"));
        ispCard.addView(AmuranUiKit.makeMutedText(this,
                "• Same Wi-Fi: Leave Relay blank and use Scan Class Wi-Fi.\n"
                        + "• Different Internet (Mobile Data <-> Home/School Wi-Fi): On any PC open AMURAN Configurator -> Network -> Start Cloudflare Tunnel, paste the wss://...trycloudflare.com link below, then Export Student Key!",
                12));

        relayUrlInput = AmuranUiKit.makeInput(this, "Cross-ISP Relay URL (wss://...trycloudflare.com or ws://...)", "");
        ispCard.addView(relayUrlInput);

        LinearLayout relayBtns = new LinearLayout(this);
        relayBtns.setOrientation(LinearLayout.HORIZONTAL);
        Button saveRelayBtn = AmuranUiKit.makeButton(this, "Save & Connect Relay", true, v -> saveRelayAndConnect());
        Button testRelayBtn = AmuranUiKit.makeButton(this, "Test Relay", false, v -> testRelayReachability());
        LinearLayout.LayoutParams rlp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        rlp.rightMargin = AmuranUiKit.dp(this, 8);
        relayBtns.addView(saveRelayBtn, rlp);
        relayBtns.addView(testRelayBtn, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        ispCard.addView(relayBtns);

        relayTestStatusView = AmuranUiKit.makeMutedText(this, "", 11.5f);
        LinearLayout.LayoutParams rtsLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        rtsLp.topMargin = AmuranUiKit.dp(this, 6);
        ispCard.addView(relayTestStatusView, rtsLp);
        page.addView(ispCard);

        // Card 3: Direct Student IP or Existing PC Key
        LinearLayout extraCard = AmuranUiKit.makeCard(this);
        extraCard.addView(AmuranUiKit.makeSectionTitle(this, "3. Direct Student IP / Import PC Key"));
        directIpInput = AmuranUiKit.makeInput(this, "Student PC IP (e.g. 192.168.1.25 or 100.x.y.z)", "");
        extraCard.addView(directIpInput);

        LinearLayout extraRow = new LinearLayout(this);
        extraRow.setOrientation(LinearLayout.HORIZONTAL);
        Button ipBtn = AmuranUiKit.makeButton(this, "Connect IP", true, v -> {
            String host = directIpInput.getText().toString().trim();
            if (host.isEmpty()) {
                Toast.makeText(this, "Enter Student PC IP", Toast.LENGTH_SHORT).show();
                return;
            }
            mgr.getClient().connectLanAgent("", host, 12100);
            Toast.makeText(this, "Connecting to " + host + ":12100...", Toast.LENGTH_SHORT).show();
            switchTab(0);
        });
        Button impBtn = AmuranUiKit.makeButton(this, "Import PC Key...", false, v -> pickKeyDocument());
        LinearLayout.LayoutParams lpB = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        lpB.rightMargin = AmuranUiKit.dp(this, 8);
        extraRow.addView(ipBtn, lpB);
        extraRow.addView(impBtn, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        extraCard.addView(extraRow);

        TextView aboutTv = AmuranUiKit.makeMutedText(this,
                "AMURAN Monitor v3.1 · Developed by BK · Reference: Veyon (GPLv2) · Master View-Only · Zero Runtime Permissions",
                11);
        LinearLayout.LayoutParams abLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        abLp.topMargin = AmuranUiKit.dp(this, 10);
        extraCard.addView(aboutTv, abLp);
        page.addView(extraCard);

        return page;
    }

    private View buildBottomNav() {
        LinearLayout nav = new LinearLayout(this);
        nav.setOrientation(LinearLayout.HORIZONTAL);
        nav.setBackgroundColor(AmuranUiKit.PANEL);
        int p = AmuranUiKit.dp(this, 8);
        nav.setPadding(p, p, p, p);

        navMonitorBtn = AmuranUiKit.makeButton(this, "Monitor", true, v -> switchTab(0));
        navKeyBtn = AmuranUiKit.makeButton(this, "Student Key & Cross-ISP", false, v -> switchTab(1));

        LinearLayout.LayoutParams lp1 = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        lp1.rightMargin = AmuranUiKit.dp(this, 8);
        nav.addView(navMonitorBtn, lp1);
        nav.addView(navKeyBtn, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        return nav;
    }

    private void switchTab(int idx) {
        pageMonitor.setVisibility(idx == 0 ? View.VISIBLE : View.GONE);
        pageKey.setVisibility(idx == 1 ? View.VISIBLE : View.GONE);
        styleNavBtn(navMonitorBtn, idx == 0);
        styleNavBtn(navKeyBtn, idx == 1);
    }

    private void styleNavBtn(Button b, boolean active) {
        b.setTextColor(active ? 0xFF03150D : AmuranUiKit.TEXT);
        b.setBackground(active
                ? AmuranUiKit.gradientBox(0xFF34D399, AmuranUiKit.ACCENT2, 0xFF10B981, 9, this)
                : AmuranUiKit.boxBg(AmuranUiKit.PANEL2, AmuranUiKit.BORDER, 9, this));
    }

    private void refreshAllUi() {
        refreshHeaderBadges();
        refreshIdentityCard();
        syncAgentTiles();
    }

    private void refreshHeaderBadges() {
        AmuranMasterClient cl = mgr.getClient();
        if (cl.isRelayConnected()) {
            statusBadge.setText("Relay Online");
            AmuranUiKit.styleBadge(this, statusBadge, "ok");
            if (modeCountTv != null) modeCountTv.setText("CROSS-ISP");
        } else if (cl.getRelayUrl().isEmpty()) {
            statusBadge.setText("LAN Ready");
            AmuranUiKit.styleBadge(this, statusBadge, "neutral");
            if (modeCountTv != null) modeCountTv.setText("LAN");
        } else {
            statusBadge.setText("Connecting");
            AmuranUiKit.styleBadge(this, statusBadge, "warn");
            if (modeCountTv != null) modeCountTv.setText("RELAY...");
        }

        AmuranCrypto.MasterBundle id = cl.getIdentity();
        if (id != null && !id.keyName.isEmpty()) {
            keyBadge.setText("Key: " + id.keyName);
            AmuranUiKit.styleBadge(this, keyBadge, "ok");
        } else {
            keyBadge.setText("No Key");
            AmuranUiKit.styleBadge(this, keyBadge, "warn");
        }

        int onCount = 0;
        int e2eeCount = 0;
        for (AmuranMasterClient.AgentState st : cl.getAgentsSnapshot()) {
            if (st.online) onCount++;
            if (st.e2eeActive) e2eeCount++;
        }
        if (onlineCountTv != null) onlineCountTv.setText(String.valueOf(onCount));
        if (e2eeCountTv != null) e2eeCountTv.setText(String.valueOf(e2eeCount));
    }

    private void refreshIdentityCard() {
        AmuranCrypto.MasterBundle id = mgr.getClient().getIdentity();
        if (id == null || id.privateKeyPem.isEmpty()) {
            identitySummaryView.setText("No Master Key generated yet. Tap 'Generate Key' above, then tap 'Export Student Key'.");
            return;
        }
        if (relayUrlInput.getText().toString().isEmpty() && !mgr.getClient().getRelayUrl().isEmpty()) {
            relayUrlInput.setText(mgr.getClient().getRelayUrl());
        }
        String shortFp = id.fingerprint.length() > 16 ? id.fingerprint.substring(0, 16) + "..." : id.fingerprint;
        identitySummaryView.setText(
                "Active Master Key: " + id.keyName + " (RSA-4096 · View-Only)\n"
                        + "Fingerprint: " + shortFp + "\n"
                        + "Tap 'Export Student Key' to save " + id.keyName + ".amuranauth for Student PCs.");
    }

    /**
     * Updates existing Student cards in-place without destroying the view tree (prevents flicker and lag).
     */
    private void syncAgentTiles() {
        List<AmuranMasterClient.AgentState> list = mgr.getClient().getAgentsSnapshot();
        if (list.isEmpty()) {
            emptyStateCard.setVisibility(View.VISIBLE);
            boolean hasKey = mgr.getClient().getIdentity() != null;
            emptyTitleTv.setText(hasKey ? "Waiting for Student PCs" : "Step 1: Generate Your Master Key");
            emptyBodyTv.setText(hasKey
                    ? "1) Import your exported .amuranauth file on each Student PC.\n2) Tap 'Scan Class Wi-Fi' above (or add a Cross-ISP Relay URL under Student Key)."
                    : "Go to 'Student Key & Cross-ISP' -> tap 'Generate Key' -> tap 'Export Student Key' -> import that file on Student PCs.");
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
        th.card = AmuranUiKit.makeCard(this);

        FrameLayout screenWrap = new FrameLayout(this);
        screenWrap.setBackground(AmuranUiKit.boxBg(0xFF040705, AmuranUiKit.BORDER, 8, this));
        LinearLayout.LayoutParams swLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, AmuranUiKit.dp(this, 180));
        swLp.bottomMargin = AmuranUiKit.dp(this, 10);

        th.thumb = new ImageView(this);
        th.thumb.setScaleType(ImageView.ScaleType.CENTER_CROP);
        screenWrap.addView(th.thumb, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));

        th.placeholderTv = new TextView(this);
        th.placeholderTv.setText("Awaiting encrypted screen...");
        th.placeholderTv.setTextColor(AmuranUiKit.MUTED);
        th.placeholderTv.setTextSize(12);
        th.placeholderTv.setGravity(Gravity.CENTER);
        screenWrap.addView(th.placeholderTv, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));

        th.card.addView(screenWrap, swLp);

        th.titleTv = new TextView(this);
        th.titleTv.setTextColor(AmuranUiKit.TEXT);
        th.titleTv.setTextSize(15.5f);
        th.titleTv.setTypeface(Typeface.DEFAULT_BOLD);
        th.card.addView(th.titleTv);

        th.metaTv = AmuranUiKit.makeMutedText(this, "", 12);
        LinearLayout.LayoutParams mLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        mLp.bottomMargin = AmuranUiKit.dp(this, 8);
        th.card.addView(th.metaTv, mLp);

        LinearLayout pillRow = new LinearLayout(this);
        pillRow.setOrientation(LinearLayout.HORIZONTAL);
        th.onlinePill = AmuranUiKit.makeBadge(this, "ONLINE", "ok");
        th.e2eePill = AmuranUiKit.makeBadge(this, "E2EE · VIEW ONLY", "ok");
        LinearLayout.LayoutParams p1 = new LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        p1.rightMargin = AmuranUiKit.dp(this, 6);
        pillRow.addView(th.onlinePill, p1);
        pillRow.addView(th.e2eePill);
        LinearLayout.LayoutParams prLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        prLp.bottomMargin = AmuranUiKit.dp(this, 10);
        th.card.addView(pillRow, prLp);

        final String agentId = st.id;
        LinearLayout btnRow = new LinearLayout(this);
        btnRow.setOrientation(LinearLayout.HORIZONTAL);
        Button viewBtn = AmuranUiKit.makeButton(this, "View Live Screen", true, v -> {
            Intent it = new Intent(MainActivity.this, RemoteViewActivity.class);
            it.putExtra(RemoteViewActivity.EXTRA_AGENT_ID, agentId);
            startActivity(it);
        });
        Button stopBtn = AmuranUiKit.makeButton(this, "Stop Student", false, v -> confirmStopStudent(agentId));
        stopBtn.setTextColor(0xFFFCA5A5);
        stopBtn.setBackground(AmuranUiKit.boxBg(0xFF281214, 0xFF6B2428, 9, this));
        LinearLayout.LayoutParams vLp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        vLp.rightMargin = AmuranUiKit.dp(this, 8);
        btnRow.addView(viewBtn, vLp);
        btnRow.addView(stopBtn);
        th.card.addView(btnRow);
        return th;
    }

    private void confirmStopStudent(final String agentId) {
        AmuranMasterClient.AgentState st = mgr.getClient().getAgent(agentId);
        String label = (st != null && !st.hostname.isEmpty()) ? st.hostname : agentId;
        new AlertDialog.Builder(this)
                .setTitle("Stop Student Monitoring")
                .setMessage("Stop background monitoring service on " + label + "?\n\nNote: It will stop running until started again on that PC.")
                .setPositiveButton("Stop Student", (d, w) -> {
                    mgr.getClient().stopStudentAgent(agentId);
                    Toast.makeText(this, "Sent E2EE stop command to " + label, Toast.LENGTH_SHORT).show();
                })
                .setNegativeButton("Cancel", null)
                .show();
    }

    private void updateTileHolderMetadata(TileHolder th, AmuranMasterClient.AgentState st) {
        th.titleTv.setText((st.hostname.isEmpty() ? st.id : st.hostname) + " · " + st.username);
        th.metaTv.setText(st.os + " · " + st.location + " · " + (st.localIp.isEmpty() ? st.tailscaleIp : st.localIp)
                + " · " + st.connectionMode.toUpperCase());
        th.onlinePill.setText(st.online ? "ONLINE" : "OFFLINE");
        AmuranUiKit.styleBadge(this, th.onlinePill, st.online ? "ok" : "warn");

        if (st.monitoringPaused) {
            th.e2eePill.setText("PAUSED (BOTH MODE)");
            AmuranUiKit.styleBadge(this, th.e2eePill, "warn");
            th.thumb.setImageDrawable(null);
            th.placeholderTv.setText("Screen Sharing Paused by Student");
            th.placeholderTv.setVisibility(View.VISIBLE);
        } else if (!st.appVersion.isEmpty() && AmuranMasterClient.isLegacyVersionBelow21(st.appVersion)) {
            th.e2eePill.setText("UPDATE ADVISED (<2.1) · VIEW ONLY");
            AmuranUiKit.styleBadge(this, th.e2eePill, "warn");
        } else {
            th.e2eePill.setText(st.e2eeActive ? "E2EE · VIEW ONLY" : "PAIRING");
            AmuranUiKit.styleBadge(this, th.e2eePill, st.e2eeActive ? "ok" : "neutral");
            if (st.latestJpeg == null || st.latestJpeg.length == 0) {
                th.placeholderTv.setText("Awaiting encrypted screen...");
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
        if (now - th.lastDecodedAt < 250) return; // Keep grid smooth without saturating UI
        th.lastDecodedAt = now;

        final byte[] jpeg = st.latestJpeg;
        final TileHolder target = th;
        bgExec.execute(() -> {
            BitmapFactory.Options opts = new BitmapFactory.Options();
            opts.inSampleSize = 2;
            Bitmap bmp = BitmapFactory.decodeByteArray(jpeg, 0, jpeg.length, opts);
            if (bmp != null) {
                runOnUiThread(() -> {
                    target.thumb.setImageBitmap(bmp);
                    target.placeholderTv.setVisibility(View.GONE);
                });
            }
        });
    }

    private void saveRelayAndConnect() {
        String rUrl = relayUrlInput.getText().toString().trim();
        AmuranCrypto.MasterBundle id = mgr.getClient().getIdentity();
        String roomId = id != null ? id.roomId : "";
        String roomSecret = id != null ? id.roomSecret : "";
        mgr.saveTransportSettings(rUrl, roomId, roomSecret);
        Toast.makeText(this, rUrl.isEmpty() ? "Cleared Relay URL (LAN mode)" : "Connecting to Cross-ISP Relay...", Toast.LENGTH_SHORT).show();
        refreshHeaderBadges();
    }

    private void testRelayReachability() {
        String raw = relayUrlInput.getText().toString().trim();
        if (raw.isEmpty()) {
            relayTestStatusView.setText("Enter a Relay URL (e.g. wss://...trycloudflare.com or ws://100.x.y.z:8443) first.");
            return;
        }
        relayTestStatusView.setText("Testing Relay health endpoint...");
        bgExec.execute(() -> {
            try {
                String httpBase = raw.replaceFirst("^wss://", "https://").replaceFirst("^ws://", "http://");
                if (httpBase.endsWith("/")) httpBase = httpBase.substring(0, httpBase.length() - 1);
                URL u = new URL(httpBase + "/health");
                HttpURLConnection conn = (HttpURLConnection) u.openConnection();
                conn.setConnectTimeout(4500);
                conn.setReadTimeout(4500);
                int code = conn.getResponseCode();
                conn.disconnect();
                runOnUiThread(() -> relayTestStatusView.setText(code == 200
                        ? "Relay Reachable (HTTP 200 OK)! Tap Save & Connect Relay."
                        : ("Relay responded with HTTP " + code)));
            } catch (Exception ex) {
                runOnUiThread(() -> relayTestStatusView.setText("Unreachable: " + ex.getMessage()));
            }
        });
    }

    private void runLanScan() {
        Toast.makeText(this, "Scanning class Wi-Fi...", Toast.LENGTH_SHORT).show();
        bgExec.execute(() -> {
            List<Map<String, Object>> found = mgr.getClient().scanLanAgentsSync();
            runOnUiThread(() -> {
                Toast.makeText(this, "Found " + found.size() + " Student PC(s)", Toast.LENGTH_SHORT).show();
                syncAgentTiles();
            });
        });
    }

    private void generateAndroidKey() {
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
                    Toast.makeText(this, "Generated Master Key: " + b.keyName + ". Now tap 'Export Student Key'.", Toast.LENGTH_LONG).show();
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
            Toast.makeText(this, "Tap 'Generate Key' first", Toast.LENGTH_SHORT).show();
            return;
        }
        String rUrl = relayUrlInput.getText().toString().trim();
        if (!rUrl.equals(mgr.getClient().getRelayUrl())) {
            mgr.saveTransportSettings(rUrl, id.roomId, id.roomSecret);
        }
        try {
            pendingOnboardingJson = AmuranCrypto.createStudentOnboardingJson(
                    id, rUrl, exportPwInput.getText().toString());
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
                Toast.makeText(this, "Saved Student Key (.amuranauth)! Import it on Student PCs.", Toast.LENGTH_LONG).show();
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
                Toast.makeText(this, "That is a Student .amuranauth file. Use Generate Key -> Export Student Key here.", Toast.LENGTH_LONG).show();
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
