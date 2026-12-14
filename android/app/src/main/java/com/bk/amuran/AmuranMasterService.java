package com.bk.amuran;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.os.IBinder;

/**
 * Lightweight foreground keepalive service and high-priority alert dispatcher for Android Master.
 * Keeps Wi-Fi / Tailscale / Cross-ISP WebSockets alive so Student uninstall requests arrive immediately.
 */
public final class AmuranMasterService extends Service {

    public static final String CHANNEL_SERVICE = "amuran_master_service";
    public static final String CHANNEL_ALERTS = "amuran_permission_alerts";
    public static final int NOTIF_SERVICE_ID = 1001;

    public static void ensureStarted(Context ctx) {
        try {
            Intent it = new Intent(ctx.getApplicationContext(), AmuranMasterService.class);
            ctx.getApplicationContext().startForegroundService(it);
        } catch (Exception ignored) {
            try {
                Intent it = new Intent(ctx.getApplicationContext(), AmuranMasterService.class);
                ctx.getApplicationContext().startService(it);
            } catch (Exception ignored2) {}
        }
    }

    public static void ensureChannels(Context ctx) {
        NotificationManager nm = (NotificationManager) ctx.getSystemService(Context.NOTIFICATION_SERVICE);
        if (nm == null) return;
        if (nm.getNotificationChannel(CHANNEL_SERVICE) == null) {
            NotificationChannel svcCh = new NotificationChannel(
                    CHANNEL_SERVICE,
                    "AMURAN Master Connection",
                    NotificationManager.IMPORTANCE_LOW);
            svcCh.setDescription("Keeps Android Master connected to Student PCs");
            svcCh.setShowBadge(false);
            nm.createNotificationChannel(svcCh);
        }
        if (nm.getNotificationChannel(CHANNEL_ALERTS) == null) {
            NotificationChannel alertCh = new NotificationChannel(
                    CHANNEL_ALERTS,
                    "Student Uninstall Approvals",
                    NotificationManager.IMPORTANCE_HIGH);
            alertCh.setDescription("Urgent approval requests when a Student PC attempts uninstall");
            alertCh.enableVibration(true);
            alertCh.setLockscreenVisibility(Notification.VISIBILITY_PUBLIC);
            nm.createNotificationChannel(alertCh);
        }
    }

    public static void postPermissionNotification(Context ctx, String agentId, String requestId,
                                                  String hostname, String username, String action) {
        try {
            ensureChannels(ctx);
            NotificationManager nm = (NotificationManager) ctx.getSystemService(Context.NOTIFICATION_SERVICE);
            if (nm == null) return;

            String host = (hostname != null && !hostname.isEmpty()) ? hostname : agentId;
            String user = (username != null && !username.isEmpty()) ? username : "Student";
            String act = (action != null && !action.isEmpty()) ? action.toUpperCase() : "UNINSTALL";

            Intent openIt = new Intent(ctx, MainActivity.class);
            openIt.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_CLEAR_TOP);
            PendingIntent openPi = PendingIntent.getActivity(
                    ctx,
                    requestId.hashCode(),
                    openIt,
                    PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);

            Intent approveIt = new Intent(ctx, PermissionActionReceiver.class);
            approveIt.setAction(PermissionActionReceiver.ACTION_RESPOND);
            approveIt.putExtra(PermissionActionReceiver.EXTRA_AGENT_ID, agentId);
            approveIt.putExtra(PermissionActionReceiver.EXTRA_REQUEST_ID, requestId);
            approveIt.putExtra(PermissionActionReceiver.EXTRA_HOST, host);
            approveIt.putExtra(PermissionActionReceiver.EXTRA_APPROVED, true);
            PendingIntent approvePi = PendingIntent.getBroadcast(
                    ctx,
                    (requestId + "_ok").hashCode(),
                    approveIt,
                    PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);

            Intent denyIt = new Intent(ctx, PermissionActionReceiver.class);
            denyIt.setAction(PermissionActionReceiver.ACTION_RESPOND);
            denyIt.putExtra(PermissionActionReceiver.EXTRA_AGENT_ID, agentId);
            denyIt.putExtra(PermissionActionReceiver.EXTRA_REQUEST_ID, requestId);
            denyIt.putExtra(PermissionActionReceiver.EXTRA_HOST, host);
            denyIt.putExtra(PermissionActionReceiver.EXTRA_APPROVED, false);
            PendingIntent denyPi = PendingIntent.getBroadcast(
                    ctx,
                    (requestId + "_no").hashCode(),
                    denyIt,
                    PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);

            Notification n = new Notification.Builder(ctx, CHANNEL_ALERTS)
                    .setSmallIcon(android.R.drawable.ic_lock_idle_lock)
                    .setContentTitle("Uninstall Permission Required (" + host + ")")
                    .setContentText(user + " on " + host + " wants to " + act + " AMURAN Monitor.")
                    .setStyle(new Notification.BigTextStyle().bigText(
                            user + " on " + host + " launched AMURAN Uninstaller (" + act + ").\nTap Approve or Deny below, or tap notification to review."))
                    .setCategory(Notification.CATEGORY_CALL)
                    .setPriority(Notification.PRIORITY_HIGH)
                    .setDefaults(Notification.DEFAULT_ALL)
                    .setAutoCancel(false)
                    .setContentIntent(openPi)
                    .addAction(new Notification.Action.Builder(null, "Approve", approvePi).build())
                    .addAction(new Notification.Action.Builder(null, "Deny", denyPi).build())
                    .build();

            nm.notify(notifIdForRequest(requestId), n);
        } catch (Exception ignored) {}
    }

    public static void cancelPermissionNotification(Context ctx, String requestId) {
        if (requestId == null || requestId.isEmpty()) return;
        try {
            NotificationManager nm = (NotificationManager) ctx.getSystemService(Context.NOTIFICATION_SERVICE);
            if (nm != null) nm.cancel(notifIdForRequest(requestId));
        } catch (Exception ignored) {}
    }

    private static int notifIdForRequest(String requestId) {
        return 2000 + Math.abs(requestId.hashCode() % 50000);
    }

    @Override
    public void onCreate() {
        super.onCreate();
        ensureChannels(this);
        Intent openIt = new Intent(this, MainActivity.class);
        openIt.addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_CLEAR_TOP);
        PendingIntent pi = PendingIntent.getActivity(
                this, 0, openIt, PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);

        Notification ongoing = new Notification.Builder(this, CHANNEL_SERVICE)
                .setSmallIcon(android.R.drawable.ic_menu_view)
                .setContentTitle("AMURAN Master Active")
                .setContentText("Monitoring connected Student PCs & Uninstall alerts")
                .setOngoing(true)
                .setContentIntent(pi)
                .build();
        startForeground(NOTIF_SERVICE_ID, ongoing);
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        MasterSessionManager.get(getApplicationContext());
        return START_STICKY;
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }
}
