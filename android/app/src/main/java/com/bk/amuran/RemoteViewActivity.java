package com.bk.amuran;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Intent;
import android.content.pm.ActivityInfo;
import android.content.res.Configuration;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.graphics.Matrix;
import android.net.Uri;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.text.TextUtils;
import android.view.GestureDetector;
import android.view.Gravity;
import android.view.MotionEvent;
import android.view.ScaleGestureDetector;
import android.view.View;
import android.view.WindowManager;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.TextView;
import android.widget.Toast;
import com.bk.amuran.core.AmuranMasterClient;
import java.io.OutputStream;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicReference;

/**
 * Full-Screen Student Monitor View (Strictly View-Only: pinch/zoom/pan + Landscape toggle + Quality selector).
 * Uses solid docked top/bottom control bars (zero floating black transparent overlays) and tap-to-hide chrome
 * in landscape for crystal-clear full-screen classroom viewing.
 */
public final class RemoteViewActivity extends Activity implements AmuranMasterClient.Observer {

    public static final String EXTRA_AGENT_ID = "agent_id";
    public static final String EXTRA_HOST_IP = "host_ip";
    private static final int REQ_SAVE_PNG = 2001;

    private MasterSessionManager mgr;
    private String agentId = "";
    private String hostIp = "";

    private LinearLayout topBar;
    private LinearLayout bottomBar;
    private View topDiv;
    private View bottomDiv;
    private ImageView imageView;
    private TextView pausedOverlay;
    private TextView titleView;
    private TextView metaView;
    private Button qualityBtn;
    private Button rotateBtn;

    private boolean isLandscape = false;
    private boolean barsVisible = true;
    private byte[] pendingSaveBytes;

    private final Matrix viewMatrix = new Matrix();
    private float currentScale = 1.0f;
    private boolean matrixInitialized = false;
    private float lastTouchX;
    private float lastTouchY;
    private ScaleGestureDetector scaleDetector;
    private GestureDetector gestureDetector;

    private final Handler uiHandler = new Handler(Looper.getMainLooper());
    private final Runnable autoHideTask = () -> {
        if (isLandscape && barsVisible) {
            setChromeVisible(false);
        }
    };

    private final ExecutorService decodeExec = Executors.newSingleThreadExecutor();
    private final AtomicReference<byte[]> pendingJpeg = new AtomicReference<>();
    private final AtomicBoolean decodeScheduled = new AtomicBoolean(false);
    private final Bitmap[] decodeRing = new Bitmap[2];
    private int decodeRingIdx = 0;
    private int lastFrameW = 0;
    private int lastFrameH = 0;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);

        agentId = getIntent().getStringExtra(EXTRA_AGENT_ID);
        if (agentId == null) agentId = "";
        hostIp = getIntent().getStringExtra(EXTRA_HOST_IP);
        if (hostIp == null) hostIp = "";
        mgr = MasterSessionManager.get(this);

        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setBackgroundColor(0xFF030605);

        // Solid docked header bar (zero translucent black box over viewport)
        topBar = new LinearLayout(this);
        topBar.setOrientation(LinearLayout.HORIZONTAL);
        topBar.setGravity(Gravity.CENTER_VERTICAL);
        topBar.setBackgroundColor(AmuranUiKit.PANEL);
        topBar.setPadding(AmuranUiKit.dp(this, 14), AmuranUiKit.dp(this, 10), AmuranUiKit.dp(this, 12), AmuranUiKit.dp(this, 10));

        LinearLayout infoCol = new LinearLayout(this);
        infoCol.setOrientation(LinearLayout.VERTICAL);
        titleView = new TextView(this);
        titleView.setTextColor(AmuranUiKit.TEXT);
        titleView.setTextSize(14);
        titleView.setTypeface(android.graphics.Typeface.DEFAULT_BOLD);
        titleView.setSingleLine(true);
        titleView.setEllipsize(TextUtils.TruncateAt.END);

        metaView = new TextView(this);
        metaView.setTextColor(0xFF34D399);
        metaView.setTextSize(11);
        metaView.setSingleLine(true);
        metaView.setEllipsize(TextUtils.TruncateAt.END);
        infoCol.addView(titleView);
        infoCol.addView(metaView);
        topBar.addView(infoCol, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));

        Button backBtn = AmuranUiKit.makePillAction(this, "Back", "normal", v -> finish());
        topBar.addView(backBtn);
        root.addView(topBar, new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT));

        topDiv = new View(this);
        topDiv.setBackgroundColor(AmuranUiKit.BORDER);
        root.addView(topDiv, new LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 1));

        // Pure unobstructed screen viewport
        FrameLayout viewport = new FrameLayout(this);
        viewport.setBackgroundColor(0xFF030605);

        imageView = new ImageView(this);
        imageView.setScaleType(ImageView.ScaleType.MATRIX);
        imageView.addOnLayoutChangeListener((v, l, t, r, b, ol, ot, or, ob) -> {
            if ((r - l) != (or - ol) || (b - t) != (ob - ot)) {
                resetFitMatrix();
            }
        });
        viewport.addView(imageView, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));

        pausedOverlay = new TextView(this);
        pausedOverlay.setText("Screen Sharing Paused by Student (Both Mode)");
        pausedOverlay.setTextColor(AmuranUiKit.WARN);
        pausedOverlay.setTextSize(15);
        pausedOverlay.setTypeface(android.graphics.Typeface.DEFAULT_BOLD);
        pausedOverlay.setGravity(Gravity.CENTER);
        pausedOverlay.setVisibility(View.GONE);
        viewport.addView(pausedOverlay, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));

        scaleDetector = new ScaleGestureDetector(this, new ScaleGestureDetector.SimpleOnScaleGestureListener() {
            @Override
            public boolean onScale(ScaleGestureDetector d) {
                float factor = d.getScaleFactor();
                float next = currentScale * factor;
                if (next >= 0.5f && next <= 6.0f) {
                    currentScale = next;
                    viewMatrix.postScale(factor, factor, d.getFocusX(), d.getFocusY());
                    imageView.setImageMatrix(viewMatrix);
                }
                return true;
            }
        });
        gestureDetector = new GestureDetector(this, new GestureDetector.SimpleOnGestureListener() {
            @Override
            public boolean onSingleTapConfirmed(MotionEvent e) {
                setChromeVisible(!barsVisible);
                return true;
            }

            @Override
            public boolean onDoubleTap(MotionEvent e) {
                resetFitMatrix();
                return true;
            }
        });

        imageView.setOnTouchListener((v, ev) -> {
            scaleDetector.onTouchEvent(ev);
            gestureDetector.onTouchEvent(ev);
            int action = ev.getActionMasked();
            if (action == MotionEvent.ACTION_DOWN) {
                lastTouchX = ev.getX();
                lastTouchY = ev.getY();
            } else if (action == MotionEvent.ACTION_MOVE && ev.getPointerCount() == 1 && !scaleDetector.isInProgress()) {
                float dx = ev.getX() - lastTouchX;
                float dy = ev.getY() - lastTouchY;
                viewMatrix.postTranslate(dx, dy);
                imageView.setImageMatrix(viewMatrix);
                lastTouchX = ev.getX();
                lastTouchY = ev.getY();
            }
            return true;
        });

        root.addView(viewport, new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f));

        bottomDiv = new View(this);
        bottomDiv.setBackgroundColor(AmuranUiKit.BORDER);
        root.addView(bottomDiv, new LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 1));

        // Solid docked bottom control bar
        bottomBar = new LinearLayout(this);
        bottomBar.setOrientation(LinearLayout.HORIZONTAL);
        bottomBar.setGravity(Gravity.CENTER_VERTICAL);
        bottomBar.setBackgroundColor(AmuranUiKit.PANEL);
        bottomBar.setPadding(AmuranUiKit.dp(this, 12), AmuranUiKit.dp(this, 9), AmuranUiKit.dp(this, 12), AmuranUiKit.dp(this, 10));

        qualityBtn = AmuranUiKit.makePillAction(this, qualityPillLabel(mgr.getWatchQuality()), "normal", v -> showQualityPicker());
        LinearLayout.LayoutParams qLp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        qLp.rightMargin = AmuranUiKit.dp(this, 8);
        bottomBar.addView(qualityBtn, qLp);

        rotateBtn = AmuranUiKit.makePillAction(this, "Landscape", "primary", v -> toggleOrientation());
        LinearLayout.LayoutParams rLp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        rLp.rightMargin = AmuranUiKit.dp(this, 8);
        bottomBar.addView(rotateBtn, rLp);

        Button saveBtn = AmuranUiKit.makePillAction(this, "Snapshot", "normal", v -> startSaveSnapshot());
        bottomBar.addView(saveBtn, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));

        root.addView(bottomBar, new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT));

        setContentView(root);
        isLandscape = getResources().getConfiguration().orientation == Configuration.ORIENTATION_LANDSCAPE;
        rotateBtn.setText(isLandscape ? "Portrait" : "Landscape");
        renderCurrentFrame();
        scheduleAutoHideIfLandscape();
    }

    private void setChromeVisible(boolean visible) {
        barsVisible = visible;
        int vis = visible ? View.VISIBLE : View.GONE;
        if (topBar != null) topBar.setVisibility(vis);
        if (topDiv != null) topDiv.setVisibility(vis);
        if (bottomBar != null) bottomBar.setVisibility(vis);
        if (bottomDiv != null) bottomDiv.setVisibility(vis);
        imageView.post(this::resetFitMatrix);
        scheduleAutoHideIfLandscape();
    }

    private void scheduleAutoHideIfLandscape() {
        uiHandler.removeCallbacks(autoHideTask);
        if (isLandscape && barsVisible) {
            uiHandler.postDelayed(autoHideTask, 3200);
        }
    }

    private String qualityPillLabel(String q) {
        if ("high".equals(q)) return "Quality: High";
        if ("medium".equals(q)) return "Quality: Med";
        if ("low".equals(q)) return "Quality: Low";
        return "Quality: Auto";
    }

    private void showQualityPicker() {
        uiHandler.removeCallbacks(autoHideTask);
        final String[] labels = new String[] {
                "Auto (Adapts to Internet Speed)",
                "High (Sharp HD)",
                "Medium (Balanced 480p)",
                "Low (Smooth on Slow Internet)"
        };
        final String[] modes = new String[] { "auto", "high", "medium", "low" };
        String cur = mgr.getWatchQuality();
        int checked = 0;
        for (int i = 0; i < modes.length; i++) {
            if (modes[i].equals(cur)) checked = i;
        }
        new AlertDialog.Builder(this)
                .setTitle("Stream Quality")
                .setSingleChoiceItems(labels, checked, (d, which) -> {
                    String nextMode = modes[which];
                    mgr.setWatchQuality(nextMode);
                    if (qualityBtn != null) qualityBtn.setText(qualityPillLabel(nextMode));
                    if (!agentId.isEmpty()) {
                        mgr.getClient().requestRemoteView(agentId, true, nextMode);
                    }
                    Toast.makeText(this, "Stream quality: " + labels[which], Toast.LENGTH_SHORT).show();
                    d.dismiss();
                    scheduleAutoHideIfLandscape();
                })
                .setOnCancelListener(d -> scheduleAutoHideIfLandscape())
                .setNegativeButton("Cancel", (d, w) -> scheduleAutoHideIfLandscape())
                .show();
    }

    private void toggleOrientation() {
        isLandscape = !isLandscape;
        setRequestedOrientation(isLandscape
                ? ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
                : ActivityInfo.SCREEN_ORIENTATION_PORTRAIT);
        rotateBtn.setText(isLandscape ? "Portrait" : "Landscape");
        setChromeVisible(true);
    }

    @Override
    public void onConfigurationChanged(Configuration newConfig) {
        super.onConfigurationChanged(newConfig);
        isLandscape = (newConfig.orientation == Configuration.ORIENTATION_LANDSCAPE);
        if (rotateBtn != null) rotateBtn.setText(isLandscape ? "Portrait" : "Landscape");
        if (!isLandscape && !barsVisible) {
            setChromeVisible(true);
        } else {
            scheduleAutoHideIfLandscape();
        }
        imageView.post(this::resetFitMatrix);
    }

    @Override
    protected void onResume() {
        super.onResume();
        mgr.attachPermissionUi(this);
        mgr.addDirectFrameListener(this);
        if (!agentId.isEmpty()) {
            mgr.getClient().requestRemoteView(agentId, true, mgr.getWatchQuality());
            mgr.getClient().requestScreenshot(agentId);
        }
        scheduleAutoHideIfLandscape();
    }

    @Override
    protected void onPause() {
        uiHandler.removeCallbacks(autoHideTask);
        mgr.detachPermissionUi(this);
        mgr.removeDirectFrameListener(this);
        if (!agentId.isEmpty()) {
            mgr.getClient().requestRemoteView(agentId, false);
        }
        super.onPause();
    }

    @Override
    protected void onDestroy() {
        uiHandler.removeCallbacksAndMessages(null);
        decodeExec.shutdownNow();
        super.onDestroy();
    }

    private void resetFitMatrix() {
        if (imageView.getDrawable() == null || imageView.getWidth() == 0 || imageView.getHeight() == 0) {
            return;
        }
        int dw = imageView.getDrawable().getIntrinsicWidth();
        int dh = imageView.getDrawable().getIntrinsicHeight();
        int vw = imageView.getWidth();
        int vh = imageView.getHeight();
        if (dw <= 0 || dh <= 0) return;

        float scale = Math.min((float) vw / dw, (float) vh / dh);
        currentScale = 1.0f;
        viewMatrix.reset();
        viewMatrix.postScale(scale, scale);
        float tx = (vw - dw * scale) * 0.5f;
        float ty = (vh - dh * scale) * 0.5f;
        viewMatrix.postTranslate(tx, ty);
        imageView.setImageMatrix(viewMatrix);
        matrixInitialized = true;
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        String nextId = intent != null ? intent.getStringExtra(EXTRA_AGENT_ID) : "";
        String nextIp = intent != null ? intent.getStringExtra(EXTRA_HOST_IP) : "";
        if (nextId == null) nextId = "";
        if (nextIp == null) nextIp = "";
        boolean same = nextId.equals(agentId)
                || (AmuranMasterClient.isNonLoopbackIp(nextIp) && nextIp.equals(hostIp));
        if (!same && !agentId.isEmpty()) {
            mgr.getClient().requestRemoteView(agentId, false);
        }
        if (!nextId.isEmpty()) agentId = nextId;
        if (!nextIp.isEmpty()) hostIp = nextIp;
        matrixInitialized = false;
        if (!agentId.isEmpty()) {
            mgr.getClient().requestRemoteView(agentId, true, mgr.getWatchQuality());
        }
        renderCurrentFrame();
    }

    private AmuranMasterClient.AgentState resolveTargetAgent() {
        AmuranMasterClient.AgentState st = mgr.getClient().getAgent(agentId);
        if (st == null && AmuranMasterClient.isNonLoopbackIp(hostIp)) {
            st = mgr.getClient().findAgentByIp(hostIp);
            if (st != null) agentId = st.id;
        }
        return st;
    }

    private void queueLatestFrameOnly(AmuranMasterClient.AgentState st) {
        if (st == null || st.monitoringPaused || st.latestJpeg == null || st.latestJpeg.length == 0) return;
        pendingJpeg.set(st.latestJpeg);
        if (decodeScheduled.compareAndSet(false, true)) {
            decodeExec.execute(this::decodeWorker);
        }
    }

    private void renderCurrentFrame() {
        AmuranMasterClient.AgentState st = resolveTargetAgent();
        if (st == null) {
            titleView.setText("Student Offline");
            metaView.setText("Reconnecting automatically...");
            return;
        }
        if (AmuranMasterClient.isNonLoopbackIp(st.localIp)) hostIp = st.localIp;
        titleView.setText((st.hostname.isEmpty() ? st.id : st.hostname) + " · " + st.username);
        metaView.setText((st.online ? "LIVE" : "RECONNECTING") + " · " + st.connectionMode.toUpperCase() + " · " + st.location);
        if (st.monitoringPaused) {
            imageView.setImageDrawable(null);
            pausedOverlay.setVisibility(View.VISIBLE);
            matrixInitialized = false;
            return;
        }
        pausedOverlay.setVisibility(View.GONE);
        queueLatestFrameOnly(st);
    }

    private void decodeWorker() {
        try {
            while (true) {
                byte[] bytes = pendingJpeg.getAndSet(null);
                if (bytes == null) break;
                int slot = decodeRingIdx & 1;
                BitmapFactory.Options opts = new BitmapFactory.Options();
                opts.inPreferredConfig = Bitmap.Config.RGB_565;
                opts.inMutable = true;
                if (decodeRing[slot] != null && !decodeRing[slot].isRecycled()) {
                    opts.inBitmap = decodeRing[slot];
                }
                Bitmap bmp;
                try {
                    bmp = BitmapFactory.decodeByteArray(bytes, 0, bytes.length, opts);
                } catch (IllegalArgumentException mismatch) {
                    opts.inBitmap = null;
                    bmp = BitmapFactory.decodeByteArray(bytes, 0, bytes.length, opts);
                }
                if (bmp != null) {
                    decodeRing[slot] = bmp;
                    decodeRingIdx = slot ^ 1;
                    final Bitmap finalBmp = bmp;
                    runOnUiThread(() -> {
                        boolean dimsChanged = (finalBmp.getWidth() != lastFrameW || finalBmp.getHeight() != lastFrameH);
                        lastFrameW = finalBmp.getWidth();
                        lastFrameH = finalBmp.getHeight();
                        imageView.setImageBitmap(finalBmp);
                        if (!matrixInitialized || dimsChanged) {
                            imageView.post(this::resetFitMatrix);
                        } else {
                            imageView.setImageMatrix(viewMatrix);
                        }
                    });
                }
            }
        } finally {
            decodeScheduled.set(false);
            if (pendingJpeg.get() != null && decodeScheduled.compareAndSet(false, true)) {
                decodeExec.execute(this::decodeWorker);
            }
        }
    }

    private void startSaveSnapshot() {
        AmuranMasterClient.AgentState st = resolveTargetAgent();
        if (st == null || st.latestJpeg == null || st.latestJpeg.length == 0) {
            Toast.makeText(this, "No live frame available yet", Toast.LENGTH_SHORT).show();
            return;
        }
        pendingSaveBytes = st.latestJpeg;
        Intent intent = new Intent(Intent.ACTION_CREATE_DOCUMENT);
        intent.addCategory(Intent.CATEGORY_OPENABLE);
        intent.setType("image/jpeg");
        String host = (st.hostname.isEmpty() ? "student" : st.hostname).replaceAll("[^A-Za-z0-9._-]", "_");
        intent.putExtra(Intent.EXTRA_TITLE, "amuran_" + host + "_" + System.currentTimeMillis() + ".jpg");
        startActivityForResult(intent, REQ_SAVE_PNG);
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode == REQ_SAVE_PNG && resultCode == RESULT_OK && data != null && pendingSaveBytes != null) {
            Uri uri = data.getData();
            if (uri != null) {
                try (OutputStream os = getContentResolver().openOutputStream(uri)) {
                    if (os != null) os.write(pendingSaveBytes);
                    Toast.makeText(this, "Snapshot saved", Toast.LENGTH_SHORT).show();
                } catch (Exception ex) {
                    Toast.makeText(this, "Save failed: " + ex.getMessage(), Toast.LENGTH_LONG).show();
                }
            }
        }
    }

    @Override public void onRelayStatusChanged(boolean connected, String detail) {}
    @Override public void onAgentsChanged() { runOnUiThread(this::renderCurrentFrame); }
    @Override public void onAgentFrameUpdated(String id) {
        if (id.equals(agentId)) {
            queueLatestFrameOnly(mgr.getClient().getAgent(id));
        }
    }
    @Override public void onError(String message) {}
}
