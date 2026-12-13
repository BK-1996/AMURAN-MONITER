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
 * Shared Cyber-Emerald UI builders for AMURAN Monitor v3.1 Android.
 */
public final class AmuranUiKit {

    public static final int BG = 0xFF040806;
    public static final int PANEL = 0xFF0B130F;
    public static final int PANEL2 = 0xFF101C16;
    public static final int BORDER = 0xFF1B3026;
    public static final int BORDER_GLOW = 0xFF10B981;
    public static final int ACCENT = 0xFF10B981;
    public static final int ACCENT2 = 0xFF059669;
    public static final int ACCENT_SOFT = 0xFF132D21;
    public static final int TEXT = 0xFFECFDF5;
    public static final int MUTED = 0xFF84A895;
    public static final int WARN = 0xFFF59E0B;
    public static final int WARN_SOFT = 0xFF2B2110;
    public static final int DANGER = 0xFFEF4444;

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
        card.setBackground(gradientBox(0xFF0E1813, 0xFF09100C, BORDER, 12, ctx));
        card.setElevation(dp(ctx, 4));
        int p = dp(ctx, 14);
        card.setPadding(p, p, p, p);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = dp(ctx, 12);
        card.setLayoutParams(lp);
        return card;
    }

    public static LinearLayout makeHeroCard(Context ctx) {
        LinearLayout card = new LinearLayout(ctx);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setBackground(gradientBox(0xFF12261D, 0xFF0A140F, 0xFF1F543D, 12, ctx));
        card.setElevation(dp(ctx, 6));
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
        tv.setTextSize(15.5f);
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
        tv.setLineSpacing(dp(ctx, 2), 1.05f);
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
        int bg = PANEL2;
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
            bg = 0xFF2B1215;
            bd = 0xFF632128;
            fg = DANGER;
        }
        tv.setTextColor(fg);
        tv.setBackground(boxBg(bg, bd, 7, ctx));
    }

    public static Button makeButton(Context ctx, String label, boolean primary, View.OnClickListener click) {
        Button b = new Button(ctx);
        b.setText(label);
        b.setAllCaps(false);
        b.setTextSize(13.5f);
        b.setTypeface(Typeface.DEFAULT_BOLD);
        b.setGravity(Gravity.CENTER);
        b.setMinHeight(dp(ctx, 42));
        b.setPadding(dp(ctx, 14), dp(ctx, 9), dp(ctx, 14), dp(ctx, 9));
        if (primary) {
            b.setTextColor(0xFF03150D);
            b.setBackground(gradientBox(0xFF34D399, ACCENT2, 0xFF10B981, 9, ctx));
        } else {
            b.setTextColor(TEXT);
            b.setBackground(boxBg(PANEL2, BORDER, 9, ctx));
        }
        if (click != null) b.setOnClickListener(click);
        return b;
    }

    public static EditText makeInput(Context ctx, String hint, String initial) {
        EditText et = new EditText(ctx);
        et.setHint(hint);
        et.setHintTextColor(0xFF5D7A6B);
        et.setTextColor(TEXT);
        et.setTextSize(13.5f);
        et.setBackground(boxBg(0xFF070D0A, BORDER, 9, ctx));
        et.setPadding(dp(ctx, 12), dp(ctx, 10), dp(ctx, 12), dp(ctx, 10));
        if (initial != null) et.setText(initial);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = dp(ctx, 8);
        et.setLayoutParams(lp);
        return et;
    }
}
