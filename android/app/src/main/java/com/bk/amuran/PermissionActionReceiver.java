package com.bk.amuran;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.widget.Toast;

/**
 * Handles Approve / Deny actions tapped directly from the Android Uninstall Permission notification.
 */
public final class PermissionActionReceiver extends BroadcastReceiver {

    public static final String ACTION_RESPOND = "com.bk.amuran.ACTION_RESPOND_PERMISSION";
    public static final String EXTRA_AGENT_ID = "agent_id";
    public static final String EXTRA_REQUEST_ID = "request_id";
    public static final String EXTRA_HOST = "hostname";
    public static final String EXTRA_APPROVED = "approved";

    @Override
    public void onReceive(Context context, Intent intent) {
        if (intent == null || !ACTION_RESPOND.equals(intent.getAction())) return;
        String agentId = intent.getStringExtra(EXTRA_AGENT_ID);
        String reqId = intent.getStringExtra(EXTRA_REQUEST_ID);
        String host = intent.getStringExtra(EXTRA_HOST);
        boolean approved = intent.getBooleanExtra(EXTRA_APPROVED, false);
        if (agentId == null || reqId == null) return;

        MasterSessionManager mgr = MasterSessionManager.get(context);
        mgr.resolvePermissionDecision(agentId, reqId, approved);
        Toast.makeText(
                context.getApplicationContext(),
                (approved ? "Approved uninstall for " : "Denied uninstall for ") + (host != null ? host : agentId),
                Toast.LENGTH_SHORT
        ).show();
    }
}
