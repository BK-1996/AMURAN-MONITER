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
 * Full-Screen Student Monitor View (Strictly View-Only: pinch/zoom/pan + Landscape toggle + snapshot save).
 * Keeps screen awake (FLAG_KEEP_SCREEN_ON) and decodes JPEG frames off the UI thread with frame coalescing
 * so live streams stay smooth without stutter or dimming.
 */
public final class RemoteViewActivity extends Activity implements AmuranMasterClient.Observer {

    public static final String EXTRA_AGENT_ID = "agent_id";
    public static final String EXTRA_HOST_IP = "host_ip";
    private static final int REQ_SAVE_PNG = 2001;

    private MasterSessionManager mgr;
    private String agentId = "";
    private String hostIp = "";
    private ImageView imageView;
    private TextView pausedOverlay;
    private TextView titleView;
    private TextView metaView;
    private Button qualityBtn;
    private Button rotateBtn;
    private boolean isLandscape = false;
    private byte[] pendingSaveBytes;

    private final Matrix viewMatrix = new Matrix();
    private float currentScale = 1.0f;
    private boolean matrixInitialized = false;
    private float lastTouchX;
    private float lastTouchY;
    private ScaleGestureDetector scaleDetector;
    private GestureDetector gestureDetector;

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
        // Prevent Android from dimming ("light dark screen") while monitoring
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);

        agentId = getIntent().getStringExtra(EXTRA_AGENT_ID);
        if (agentId == null) agentId = "";
        hostIp = getIntent().getStringExtra(EXTRA_HOST_IP);
        if (hostIp == null) hostIp = "";
        mgr = MasterSessionManager.get(this);

        FrameLayout root = new FrameLayout(this);
        root.setBackgroundColor(0xFF030605);

        imageView = new ImageView(this);
        imageView.setScaleType(ImageView.ScaleType.MATRIX);
        imageView.setLayerType(View.LAYER_TYPE_HARDWARE, null);
        imageView.addOnLayoutChangeListener((v, l, t, r, b, ol, ot, or, ob) -> {
            if ((r - l) != (or - ol) || (b - t) != (ob - ot)) {
                resetFitMatrix();
            }
        });
        root.addView(imageView, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));

        pausedOverlay = new TextView(this);
        pausedOverlay.setText("Screen Sharing Paused by Student (Both Mode)");
        pausedOverlay.setTextColor(AmuranUiKit.WARN);
        pausedOverlay.setTextSize(15);
        pausedOverlay.setTypeface(android.graphics.Typeface.DEFAULT_BOLD);
        pausedOverlay.setGravity(Gravity.CENTER);
        pausedOverlay.setVisibility(View.GONE);
        root.addView(pausedOverlay, new FrameLayout.LayoutParams(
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

        LinearLayout topHudWrap = new LinearLayout(this);
        topHudWrap.setOrientation(LinearLayout.VERTICAL);
        topHudWrap.setPadding(AmuranUiKit.dp(this, 10), AmuranUiKit.dp(this, 10), AmuranUiKit.dp(this, 10), 0);

        LinearLayout topHud = new LinearLayout(this);
        topHud.setOrientation(LinearLayout.HORIZONTAL);
        topHud.setGravity(Gravity.CENTER_VERTICAL);
        topHud.setBackground(AmuranUiKit.boxBg(0xD8050A08, 0x33FFFFFF, 16, this));
        topHud.setPadding(AmuranUiKit.dp(this, 12), AmuranUiKit.dp(this, 8), AmuranUiKit.dp(this, 10), AmuranUiKit.dp(this, 8));

        LinearLayout infoCol = new LinearLayout(this);
        infoCol.setOrientation(LinearLayout.VERTICAL);
        titleView = new TextView(this);
        titleView.setTextColor(0xFFFFFFFF);
        titleView.setTextSize(13);
        titleView.setTypeface(android.graphics.Typeface.DEFAULT_BOLD);
        metaView = new TextView(this);
        metaView.setTextColor(0xFF34D399);
        metaView.setTextSize(10.5f);
        infoCol.addView(titleView);
        infoCol.addView(metaView);
        topHud.addView(infoCol, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));

        qualityBtn = AmuranUiKit.makePillAction(this, qualityPillLabel(mgr.getWatchQuality()), "normal", v -> showQualityPicker());
        LinearLayout.LayoutParams qLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        qLp.rightMargin = AmuranUiKit.dp(this, 6);
        topHud.addView(qualityBtn, qLp);

        rotateBtn = AmuranUiKit.makePillAction(this, "Rotate", "primary", v -> toggleOrientation());
        LinearLayout.LayoutParams rotLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        rotLp.rightMargin = AmuranUiKit.dp(this, 6);
        topHud.addView(rotateBtn, rotLp);

        View saveBtn = AmuranUiKit.makePillAction(this, "Snap", "normal", v -> startSaveSnapshot());
        LinearLayout.LayoutParams btnLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        btnLp.rightMargin = AmuranUiKit.dp(this, 6);
        topHud.addView(saveBtn, btnLp);

        topHud.addView(AmuranUiKit.makePillAction(this, "Back", "normal", v -> finish()));

        topHudWrap.addView(topHud, new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT));
        root.addView(topHudWrap, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.WRAP_CONTENT, Gravity.TOP));

        setContentView(root);
        isLandscape = getResources().getConfiguration().orientation == Configuration.ORIENTATION_LANDSCAPE;
        rotateBtn.setText(isLandscape ? "Portrait" : "Rotate");
        renderCurrentFrame();
    }

    private String qualityPillLabel(String q) {
        if ("high".equals(q)) return "HD";
        if ("medium".equals(q)) return "Med";
        if ("low".equals(q)) return "Low";
        return "Auto";
    }

    private void showQualityPicker() {
        final String[] labels = new String[] {
                "Auto (Adapts to Mobile/Wi-Fi Speed)",
                "High (Sharp HD)",
                "Medium (480p Balanced)",
                "Low (Low-Data / Slow Internet)"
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
                })
                .setNegativeButton("Cancel", null)
                .show();
    }

    private void toggleOrientation() {
        isLandscape = !isLandscape;
        setRequestedOrientation(isLandscape
                ? ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
                : ActivityInfo.SCREEN_ORIENTATION_PORTRAIT);
        rotateBtn.setText(isLandscape ? "Portrait" : "Landscape");
    }

    @Override
    public void onConfigurationChanged(Configuration newConfig) {
        super.onConfigurationChanged(newConfig);
        isLandscape = (newConfig.orientation == Configuration.ORIENTATION_LANDSCAPE);
        if (rotateBtn != null) rotateBtn.setText(isLandscape ? "Portrait" : "Landscape");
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
    }

    @Override
    protected void onPause() {
        mgr.detachPermissionUi(this);
        mgr.removeDirectFrameListener(this);
        if (!agentId.isEmpty()) {
            mgr.getClient().requestRemoteView(agentId, false);
        }
        super.onPause();
    }

    @Override
    protected void onDestroy() {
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
            mgr.getClient().requestRemoteView(agentId, true);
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
            metaView.setText(agentId);
            return;
        }
        if (AmuranMasterClient.isNonLoopbackIp(st.localIp)) hostIp = st.localIp;
        titleView.setText((st.hostname.isEmpty() ? st.id : st.hostname) + " · " + st.username);
        metaView.setText(st.connectionMode.toUpperCase() + " · " + st.location + " · " + st.screenWidth + "x" + st.screenHeight);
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
