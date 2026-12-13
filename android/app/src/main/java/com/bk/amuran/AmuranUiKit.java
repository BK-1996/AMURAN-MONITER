package com.bk.amuran;

import android.content.Context;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.view.Gravity;
import android.view.View;
import android.widget.Button;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.TextView;

/**
 * Shared Cyber-Emerald NOC & Cinema UI builders for AMURAN Monitor v3.1 Android.
 */
public final class AmuranUiKit {

    public static final int BG = 0xFF050907;
    public static final int SURFACE = 0xFF060B09;
    public static final int PANEL = 0xFF0B1410;
    public static final int PANEL2 = 0xFF0D1712;
    public static final int BORDER = 0xFF1E352A;
    public static final int ACCENT = 0xFF10B981;
    public static final int ACCENT2 = 0xFF059669;
    public static final int ACCENT_SOFT = 0xFF132D21;
    public static final int TEXT = 0xFFECFDF5;
    public static final int MUTED = 0xFF7FA692;
    public static final int WARN = 0xFFF59E0B;
    public static final int WARN_SOFT = 0xFF2B2110;
    public static final int DANGER_BG = 0xFF2B1215;
    public static final int DANGER_BORDER = 0xFF6B2428;
    public static final int DANGER_TEXT = 0xFFFCA5A5;

    private AmuranUiKit() {}

    public static int dp(Context ctx, int dp) {
        return Math.round(dp * ctx.getResources().getDisplayMetrics().density);
    }

    public static GradientDrawable boxBg(int fillColor, int borderColor, int radiusDp, Context ctx) {
        GradientDrawable gd = new GradientDrawable();
        gd.setColor(fillColor);
        gd.setCornerRadius(dp(ctx, radiusDp));
        if (borderColor != 0) {
            gd.setStroke(Math.max(1, dp(ctx, 1)), borderColor);
        }
        return gd;
    }

    public static GradientDrawable gradientBox(int topColor, int bottomColor, int borderColor, int radiusDp, Context ctx) {
        GradientDrawable gd = new GradientDrawable(GradientDrawable.Orientation.TL_BR, new int[]{topColor, bottomColor});
        gd.setCornerRadius(dp(ctx, radiusDp));
        if (borderColor != 0) {
            gd.setStroke(Math.max(1, dp(ctx, 1)), borderColor);
        }
        return gd;
    }

    public static LinearLayout makeCard(Context ctx) {
        LinearLayout card = new LinearLayout(ctx);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setBackground(boxBg(PANEL2, BORDER, 16, ctx));
        card.setElevation(dp(ctx, 4));
        int p = dp(ctx, 14);
        card.setPadding(p, p, p, p);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = dp(ctx, 12);
        card.setLayoutParams(lp);
        return card;
    }

    public static TextView makeSectionTitle(Context ctx, String text) {
        TextView tv = new TextView(ctx);
        tv.setText(text);
        tv.setTextColor(TEXT);
        tv.setTextSize(15);
        tv.setTypeface(Typeface.DEFAULT_BOLD);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = dp(ctx, 6);
        tv.setLayoutParams(lp);
        return tv;
    }

    public static TextView makeMutedText(Context ctx, String text, float sp) {
        TextView tv = new TextView(ctx);
        tv.setText(text);
        tv.setTextColor(MUTED);
        tv.setTextSize(sp);
        tv.setLineSpacing(dp(ctx, 2), 1.06f);
        return tv;
    }

    public static TextView makeBadge(Context ctx, String text, String tone) {
        TextView tv = new TextView(ctx);
        tv.setText(text);
        tv.setTextSize(11);
        tv.setTypeface(Typeface.DEFAULT_BOLD);
        tv.setPadding(dp(ctx, 9), dp(ctx, 4), dp(ctx, 9), dp(ctx, 4));
        styleBadge(ctx, tv, tone);
        return tv;
    }

    public static void styleBadge(Context ctx, TextView tv, String tone) {
        int bg = 0xFF122019;
        int bd = BORDER;
        int fg = MUTED;
        if ("ok".equals(tone)) {
            bg = ACCENT_SOFT;
            bd = 0xFF1F5E42;
            fg = 0xFF34D399;
        } else if ("warn".equals(tone)) {
            bg = WARN_SOFT;
            bd = 0xFF694814;
            fg = WARN;
        } else if ("danger".equals(tone)) {
            bg = DANGER_BG;
            bd = DANGER_BORDER;
            fg = DANGER_TEXT;
        } else if ("overlay_ok".equals(tone)) {
            bg = 0xB8040806;
            bd = 0xFF1F5E42;
            fg = 0xFF34D399;
        } else if ("overlay".equals(tone)) {
            bg = 0xB8040806;
            bd = 0x33FFFFFF;
            fg = TEXT;
        }
        tv.setTextColor(fg);
        tv.setBackground(boxBg(bg, bd, 8, ctx));
    }

    public static Button makeButton(Context ctx, String label, boolean primary, View.OnClickListener click) {
        Button b = new Button(ctx);
        b.setText(label);
        b.setAllCaps(false);
        b.setTextSize(13);
        b.setTypeface(Typeface.DEFAULT_BOLD);
        b.setGravity(Gravity.CENTER);
        b.setMinHeight(dp(ctx, 38));
        b.setMinimumHeight(dp(ctx, 38));
        b.setMinimumWidth(0);
        b.setPadding(dp(ctx, 13), dp(ctx, 7), dp(ctx, 13), dp(ctx, 7));
        if (primary) {
            b.setTextColor(0xFF03150D);
            b.setBackground(gradientBox(0xFF34D399, ACCENT, ACCENT, 11, ctx));
        } else {
            b.setTextColor(TEXT);
            b.setBackground(boxBg(0xFF13221B, 0xFF233B30, 11, ctx));
        }
        if (click != null) b.setOnClickListener(click);
        return b;
    }

    public static Button makePillAction(Context ctx, String label, String kind, View.OnClickListener click) {
        Button b = new Button(ctx);
        b.setText(label);
        b.setAllCaps(false);
        b.setTextSize(12);
        b.setTypeface(Typeface.DEFAULT_BOLD);
        b.setGravity(Gravity.CENTER);
        b.setMinHeight(dp(ctx, 32));
        b.setMinimumHeight(dp(ctx, 32));
        b.setMinimumWidth(0);
        b.setPadding(dp(ctx, 12), dp(ctx, 5), dp(ctx, 12), dp(ctx, 5));
        if ("primary".equals(kind)) {
            b.setTextColor(0xFF03150D);
            b.setBackground(boxBg(ACCENT, ACCENT, 10, ctx));
        } else if ("danger".equals(kind)) {
            b.setTextColor(DANGER_TEXT);
            b.setBackground(boxBg(DANGER_BG, DANGER_BORDER, 10, ctx));
        } else {
            b.setTextColor(TEXT);
            b.setBackground(boxBg(0x22FFFFFF, 0x33FFFFFF, 10, ctx));
        }
        if (click != null) b.setOnClickListener(click);
        return b;
    }

    public static EditText makeInput(Context ctx, String hint, String initial) {
        EditText et = new EditText(ctx);
        et.setHint(hint);
        et.setHintTextColor(0xFF5D7A6B);
        et.setTextColor(TEXT);
        et.setTextSize(13);
        et.setBackground(boxBg(SURFACE, 0xFF1A2D24, 11, ctx));
        et.setPadding(dp(ctx, 12), dp(ctx, 10), dp(ctx, 12), dp(ctx, 10));
        if (initial != null) et.setText(initial);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = dp(ctx, 8);
        et.setLayoutParams(lp);
        return et;
    }
}
