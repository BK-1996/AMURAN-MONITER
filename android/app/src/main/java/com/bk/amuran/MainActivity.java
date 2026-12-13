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
 * AMURAN Monitor v3.1 Android Console — Simple Master Role Only (View-Only).
 *  - Generates RSA-4096 Master Key and exports .amuranauth for Student PCs.
 *  - Monitors Student screens live (View-Only, zero remote control).
 *  - Uses Android Document Picker (SAF) for zero runtime permission prompts.
 */
public final class MainActivity extends Activity implements AmuranMasterClient.Observer {

    private static final int REQ_EXPORT_AUTH = 1002;
    private static final int REQ_IMPORT_DOC = 1001;

    private MasterSessionManager mgr;
    private TextView statusBadge;
    private TextView keyBadge;

    private LinearLayout pageMonitor;
    private LinearLayout pageKey;
    private Button navMonitorBtn;
    private Button navKeyBtn;

    private LinearLayout agentsHost;
    private TextView identitySummaryView;
    private EditText keyNameInput;
    private EditText locationInput;
    private EditText exportPwInput;
    private EditText relayUrlInput;
    private EditText directIpInput;
    private String pendingOnboardingJson = "";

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
                AmuranUiKit.dp(this, 32), AmuranUiKit.dp(this, 32));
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
        subTitle.setText("MASTER · VIEW-ONLY · BY BK");
        subTitle.setTextColor(AmuranUiKit.MUTED);
        subTitle.setTextSize(10.5f);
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
        LinearLayout.LayoutParams dLp = new LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 1);
        dLp.topMargin = AmuranUiKit.dp(this, 8);
        hdr.addView(divider, dLp);
        return hdr;
    }

    private LinearLayout buildMonitorPage() {
        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);

        LinearLayout bar = AmuranUiKit.makeCard(this);
        LinearLayout actRow = new LinearLayout(this);
        actRow.setOrientation(LinearLayout.HORIZONTAL);
        Button scanBtn = AmuranUiKit.makeButton(this, "Scan Class Wi-Fi", true, v -> runLanScan());
        Button wakeBtn = AmuranUiKit.makeButton(this, "Refresh Screens", false, v -> {
            for (AmuranMasterClient.AgentState st : mgr.getClient().getAgentsSnapshot()) {
                if (st.online && st.e2eeActive) {
                    mgr.getClient().requestScreenshot(st.id);
                }
            }
            Toast.makeText(this, "Refreshing student screens...", Toast.LENGTH_SHORT).show();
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

    private LinearLayout buildKeyPage() {
        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);

        // Card 1: Generate Master Key & Export .amuranauth for Student PC
        LinearLayout genCard = AmuranUiKit.makeCard(this);
        genCard.addView(AmuranUiKit.makeSectionTitle(this, "1. Generate Master Key & Export for Student PC"));
        genCard.addView(AmuranUiKit.makeMutedText(this,
                "Generate an RSA-4096 Master Key on Android, then save the .amuranauth key file and import it on each Student PC.", 12));

        keyNameInput = AmuranUiKit.makeInput(this, "Key name (e.g. classroom1)", "classroom1");
        locationInput = AmuranUiKit.makeInput(this, "Classroom / Location", "Lab-01");
        exportPwInput = AmuranUiKit.makeInput(this, "Student import password (optional)", "");
        exportPwInput.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        relayUrlInput = AmuranUiKit.makeInput(this, "Optional Cross-ISP Relay URL (wss://... or ws://...)", "");

        genCard.addView(keyNameInput);
        genCard.addView(locationInput);
        genCard.addView(exportPwInput);
        genCard.addView(relayUrlInput);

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

        // Card 2: Direct Student IP or Existing PC Key (Optional)
        LinearLayout extraCard = AmuranUiKit.makeCard(this);
        extraCard.addView(AmuranUiKit.makeSectionTitle(this, "2. Connect Student IP / Optional Import"));
        directIpInput = AmuranUiKit.makeInput(this, "Student PC IP (e.g. 192.168.1.25)", "");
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
        navKeyBtn = AmuranUiKit.makeButton(this, "Student Key", false, v -> switchTab(1));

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
        b.setTextColor(active ? 0xFF04140D : AmuranUiKit.TEXT);
        b.setBackground(AmuranUiKit.boxBg(
                active ? AmuranUiKit.ACCENT : AmuranUiKit.PANEL2,
                active ? AmuranUiKit.ACCENT : AmuranUiKit.BORDER, 7, this));
    }

    private void refreshAllUi() {
        refreshHeaderBadges();
        refreshIdentityCard();
        refreshAgentsList();
    }

    private void refreshHeaderBadges() {
        AmuranMasterClient cl = mgr.getClient();
        if (cl.isRelayConnected()) {
            statusBadge.setText("Relay Online");
            AmuranUiKit.styleBadge(this, statusBadge, "ok");
        } else if (cl.getRelayUrl().isEmpty()) {
            statusBadge.setText("LAN Ready");
            AmuranUiKit.styleBadge(this, statusBadge, "neutral");
        } else {
            statusBadge.setText("Connecting");
            AmuranUiKit.styleBadge(this, statusBadge, "warn");
        }

        AmuranCrypto.MasterBundle id = cl.getIdentity();
        if (id != null && !id.keyName.isEmpty()) {
            keyBadge.setText("Key: " + id.keyName);
            AmuranUiKit.styleBadge(this, keyBadge, "ok");
        } else {
            keyBadge.setText("No Key");
            AmuranUiKit.styleBadge(this, keyBadge, "warn");
        }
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

    private void refreshAgentsList() {
        agentsHost.removeAllViews();
        List<AmuranMasterClient.AgentState> list = mgr.getClient().getAgentsSnapshot();

        if (list.isEmpty()) {
            LinearLayout empty = AmuranUiKit.makeCard(this);
            boolean hasKey = mgr.getClient().getIdentity() != null;
            empty.addView(AmuranUiKit.makeSectionTitle(this,
                    hasKey ? "Waiting for Student PCs" : "Step 1: Generate Your Master Key"));
            empty.addView(AmuranUiKit.makeMutedText(this,
                    hasKey
                            ? "1) Import your exported .amuranauth file on each Student PC.\n2) Tap 'Scan Class Wi-Fi' above to discover and view Student screens."
                            : "Go to the 'Student Key' tab -> tap 'Generate Key' -> tap 'Export Student Key' -> import that file on the Student PC.",
                    12.5f));
            if (!hasKey) {
                Button goBtn = AmuranUiKit.makeButton(this, "Go to Student Key", true, v -> switchTab(1));
                LinearLayout.LayoutParams gLp = new LinearLayout.LayoutParams(
                        LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
                gLp.topMargin = AmuranUiKit.dp(this, 10);
                empty.addView(goBtn, gLp);
            }
            agentsHost.addView(empty);
            return;
        }

        for (AmuranMasterClient.AgentState st : list) {
            agentsHost.addView(buildStudentCard(st));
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
                        LinearLayout.LayoutParams.MATCH_PARENT, AmuranUiKit.dp(this, 175));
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
        TextView e2eePill = AmuranUiKit.makeBadge(this, st.e2eeActive ? "E2EE · VIEW ONLY" : "PAIRING", st.e2eeActive ? "ok" : "neutral");
        LinearLayout.LayoutParams p1 = new LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        p1.rightMargin = AmuranUiKit.dp(this, 6);
        pillRow.addView(onlinePill, p1);
        pillRow.addView(e2eePill);
        LinearLayout.LayoutParams prLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        prLp.bottomMargin = AmuranUiKit.dp(this, 10);
        card.addView(pillRow, prLp);

        Button viewBtn = AmuranUiKit.makeButton(this, "View Full Screen", true, v -> {
            Intent it = new Intent(MainActivity.this, RemoteViewActivity.class);
            it.putExtra(RemoteViewActivity.EXTRA_AGENT_ID, st.id);
            startActivity(it);
        });
        card.addView(viewBtn);
        return card;
    }

    private void runLanScan() {
        Toast.makeText(this, "Scanning class Wi-Fi...", Toast.LENGTH_SHORT).show();
        Executors.newSingleThreadExecutor().execute(() -> {
            List<Map<String, Object>> found = mgr.getClient().scanLanAgentsSync();
            runOnUiThread(() -> {
                Toast.makeText(this, "Found " + found.size() + " Student PC(s)", Toast.LENGTH_SHORT).show();
                refreshAgentsList();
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
        Executors.newSingleThreadExecutor().execute(() -> {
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
