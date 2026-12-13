package com.bk.amuran;

import android.app.Activity;
import android.content.Intent;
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
import android.widget.FrameLayout;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.TextView;
import android.widget.Toast;
import com.bk.amuran.core.AmuranMasterClient;
import java.io.OutputStream;

/**
 * Full-Screen Student Monitor View (Strictly View-Only: pinch/zoom/pan + snapshot save only).
 * Zero remote mouse, keyboard, power, lock, or command controls exist on Android.
 */
public final class RemoteViewActivity extends Activity implements AmuranMasterClient.Observer {

    public static final String EXTRA_AGENT_ID = "agent_id";
    private static final int REQ_SAVE_PNG = 2001;

    private MasterSessionManager mgr;
    private String agentId = "";
    private ImageView imageView;
    private TextView titleView;
    private TextView metaView;
    private byte[] pendingSaveBytes;

    private final Matrix viewMatrix = new Matrix();
    private float currentScale = 1.0f;
    private boolean matrixInitialized = false;
    private float lastTouchX;
    private float lastTouchY;
    private ScaleGestureDetector scaleDetector;
    private GestureDetector gestureDetector;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        agentId = getIntent().getStringExtra(EXTRA_AGENT_ID);
        if (agentId == null) agentId = "";
        mgr = MasterSessionManager.get(this);

        FrameLayout root = new FrameLayout(this);
        root.setBackgroundColor(0xFF000000);

        imageView = new ImageView(this);
        imageView.setScaleType(ImageView.ScaleType.MATRIX);
        root.addView(imageView, new FrameLayout.LayoutParams(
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

        LinearLayout topHud = new LinearLayout(this);
        topHud.setOrientation(LinearLayout.HORIZONTAL);
        topHud.setGravity(Gravity.CENTER_VERTICAL);
        topHud.setBackgroundColor(0xCC050807);
        topHud.setPadding(AmuranUiKit.dp(this, 12), AmuranUiKit.dp(this, 10), AmuranUiKit.dp(this, 12), AmuranUiKit.dp(this, 10));

        LinearLayout infoCol = new LinearLayout(this);
        infoCol.setOrientation(LinearLayout.VERTICAL);
        titleView = new TextView(this);
        titleView.setTextColor(AmuranUiKit.TEXT);
        titleView.setTextSize(14);
        titleView.setTypeface(android.graphics.Typeface.DEFAULT_BOLD);
        metaView = new TextView(this);
        metaView.setTextColor(AmuranUiKit.MUTED);
        metaView.setTextSize(11);
        infoCol.addView(titleView);
        infoCol.addView(metaView);
        LinearLayout.LayoutParams infoLp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        topHud.addView(infoCol, infoLp);

        TextView viewOnlyPill = AmuranUiKit.makeBadge(this, "VIEW ONLY · CONTROL DISABLED", "ok");
        LinearLayout.LayoutParams pillLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        pillLp.rightMargin = AmuranUiKit.dp(this, 8);
        topHud.addView(viewOnlyPill, pillLp);

        View saveBtn = AmuranUiKit.makeButton(this, "Snapshot", false, v -> startSaveSnapshot());
        LinearLayout.LayoutParams btnLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        btnLp.rightMargin = AmuranUiKit.dp(this, 6);
        topHud.addView(saveBtn, btnLp);

        View closeBtn = AmuranUiKit.makeButton(this, "Close", false, v -> finish());
        topHud.addView(closeBtn);

        root.addView(topHud, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.WRAP_CONTENT, Gravity.TOP));

        setContentView(root);
        renderCurrentFrame();
    }

    @Override
    protected void onResume() {
        super.onResume();
        mgr.addListener(this);
        if (!agentId.isEmpty()) {
            mgr.getClient().requestRemoteView(agentId, true);
            mgr.getClient().requestScreenshot(agentId);
        }
    }

    @Override
    protected void onPause() {
        mgr.removeListener(this);
        if (!agentId.isEmpty()) {
            mgr.getClient().requestRemoteView(agentId, false);
        }
        super.onPause();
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

    private void renderCurrentFrame() {
        AmuranMasterClient.AgentState st = mgr.getClient().getAgent(agentId);
        if (st == null) {
            titleView.setText("Student Offline");
            metaView.setText(agentId);
            return;
        }
        titleView.setText((st.hostname.isEmpty() ? st.id : st.hostname) + " · " + st.username);
        metaView.setText(st.connectionMode.toUpperCase() + " · " + st.location + " · " + st.screenWidth + "x" + st.screenHeight);
        if (st.latestJpeg != null && st.latestJpeg.length > 0) {
            Bitmap bmp = BitmapFactory.decodeByteArray(st.latestJpeg, 0, st.latestJpeg.length);
            if (bmp != null) {
                imageView.setImageBitmap(bmp);
                if (!matrixInitialized) {
                    imageView.post(this::resetFitMatrix);
                } else {
                    imageView.setImageMatrix(viewMatrix);
                }
            }
        }
    }

    private void startSaveSnapshot() {
        AmuranMasterClient.AgentState st = mgr.getClient().getAgent(agentId);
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
    @Override public void onAgentsChanged() { renderCurrentFrame(); }
    @Override public void onAgentFrameUpdated(String id) { if (id.equals(agentId)) renderCurrentFrame(); }
    @Override public void onError(String message) {}
}
