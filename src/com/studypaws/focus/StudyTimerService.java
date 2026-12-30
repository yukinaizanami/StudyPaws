package com.studypaws.focus;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.os.PowerManager;

public class StudyTimerService extends Service {
    public static final String CHANNEL_TIMER = "studypaws_timer";
    public static final String CHANNEL_ALERTS = "studypaws_alerts";
    public static final int NOTIF_ID_TIMER = 1001;
    public static final int NOTIF_ID_ALERT = 1002;

    public static final String ACTION_UPDATE = "com.studypaws.focus.UPDATE";
    public static final String ACTION_STOP = "com.studypaws.focus.STOP";
    public static final String ACTION_ALERT = "com.studypaws.focus.ALERT";
    public static final String ACTION_TOGGLE_PAUSE = "com.studypaws.focus.TOGGLE_PAUSE";
    public static final String ACTION_SKIP_PHASE = "com.studypaws.focus.SKIP_PHASE";
    public static final String ACTION_EMERGENCY_EXIT = "com.studypaws.focus.EMERGENCY_EXIT";
    public static final String ACTION_SCHEDULE_BREAK = "com.studypaws.focus.SCHEDULE_BREAK";
    public static final String ACTION_CANCEL_BREAK = "com.studypaws.focus.CANCEL_BREAK";
    public static final String ACTION_BREAK_OVER = "com.studypaws.focus.BREAK_OVER";

    public static final String EXTRA_TITLE = "title";
    public static final String EXTRA_TEXT = "text";
    public static final String EXTRA_RUNNING = "running";
    public static final String EXTRA_LOCKED = "locked";
    public static final String EXTRA_END_TIME_MS = "end_time_ms";

    private PowerManager.WakeLock wakeLock;
    private final Handler breakHandler = new Handler(Looper.getMainLooper());
    private final Runnable breakReturnRunnable = new Runnable() {
        @Override
        public void run() {
            showAlert("Break Over — Back to Focus! 🎯", "Returning to StudyPaws for your next study session.");
            try {
                Intent ui = new Intent(StudyTimerService.this, MainActivity.class);
                ui.setAction(ACTION_BREAK_OVER);
                ui.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_REORDER_TO_FRONT | Intent.FLAG_ACTIVITY_CLEAR_TOP);
                startActivity(ui);
            } catch (Throwable ignored) {}
        }
    };

    public static void ensureChannels(Context ctx) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            NotificationManager nm = (NotificationManager) ctx.getSystemService(Context.NOTIFICATION_SERVICE);
            if (nm == null) return;

            NotificationChannel timerCh = new NotificationChannel(
                    CHANNEL_TIMER,
                    "Active Study Timer",
                    NotificationManager.IMPORTANCE_LOW
            );
            timerCh.setDescription("Shows your running focus or break countdown");
            timerCh.setShowBadge(false);
            timerCh.enableVibration(false);
            timerCh.setSound(null, null);
            nm.createNotificationChannel(timerCh);

            NotificationChannel alertCh = new NotificationChannel(
                    CHANNEL_ALERTS,
                    "Focus & Break Alerts",
                    NotificationManager.IMPORTANCE_HIGH
            );
            alertCh.setDescription("Notifies you when focus ends or break chat unlocks");
            alertCh.enableVibration(true);
            nm.createNotificationChannel(alertCh);
        }
    }

    @Override
    public void onCreate() {
        super.onCreate();
        ensureChannels(this);
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        if (intent == null || intent.getAction() == null) {
            return START_NOT_STICKY;
        }
        String action = intent.getAction();
        if (ACTION_STOP.equals(action)) {
            breakHandler.removeCallbacks(breakReturnRunnable);
            releaseWakeLock();
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N) {
                stopForeground(STOP_FOREGROUND_REMOVE);
            } else {
                stopForeground(true);
            }
            stopSelf();
            return START_NOT_STICKY;
        }

        if (ACTION_CANCEL_BREAK.equals(action)) {
            breakHandler.removeCallbacks(breakReturnRunnable);
            return START_NOT_STICKY;
        }

        if (ACTION_SCHEDULE_BREAK.equals(action)) {
            breakHandler.removeCallbacks(breakReturnRunnable);
            long endMs = intent.getLongExtra(EXTRA_END_TIME_MS, 0L);
            long delay = endMs - System.currentTimeMillis();
            if (delay > 0L) {
                acquireWakeLock();
                Notification breakNotif = buildTimerNotification(
                        "StudyPaws — Break Active ☕",
                        "Free to use other apps • Returning automatically when break ends",
                        true,
                        false
                );
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    startForeground(NOTIF_ID_TIMER, breakNotif, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK);
                } else {
                    startForeground(NOTIF_ID_TIMER, breakNotif);
                }
                breakHandler.postDelayed(breakReturnRunnable, delay);
                return START_STICKY;
            }
            return START_NOT_STICKY;
        }

        if (ACTION_ALERT.equals(action)) {
            String title = intent.getStringExtra(EXTRA_TITLE);
            String text = intent.getStringExtra(EXTRA_TEXT);
            showAlert(title != null ? title : "StudyPaws", text != null ? text : "Session update");
            return START_NOT_STICKY;
        }

        if (ACTION_TOGGLE_PAUSE.equals(action) || ACTION_SKIP_PHASE.equals(action)) {
            Intent ui = new Intent(this, MainActivity.class);
            ui.setAction(action);
            ui.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_SINGLE_TOP);
            startActivity(ui);
            return START_NOT_STICKY;
        }

        if (ACTION_UPDATE.equals(action)) {
            String title = intent.getStringExtra(EXTRA_TITLE);
            String text = intent.getStringExtra(EXTRA_TEXT);
            boolean running = intent.getBooleanExtra(EXTRA_RUNNING, false);
            boolean locked = intent.getBooleanExtra(EXTRA_LOCKED, false);

            if (running) {
                acquireWakeLock();
            } else {
                releaseWakeLock();
            }

            Notification notification = buildTimerNotification(
                    title != null ? title : "StudyPaws Focus",
                    text != null ? text : "Ready to study",
                    running,
                    locked
            );
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                startForeground(NOTIF_ID_TIMER, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK);
            } else {
                startForeground(NOTIF_ID_TIMER, notification);
            }
            return START_STICKY;
        }

        return START_NOT_STICKY;
    }

    private Notification buildTimerNotification(String title, String text, boolean running, boolean locked) {
        int pendingFlags = Build.VERSION.SDK_INT >= Build.VERSION_CODES.M
                ? PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE
                : PendingIntent.FLAG_UPDATE_CURRENT;

        Intent openIntent = new Intent(this, MainActivity.class);
        openIntent.addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_CLEAR_TOP);
        PendingIntent openPi = PendingIntent.getActivity(this, 0, openIntent, pendingFlags);

        Notification.Builder builder = Build.VERSION.SDK_INT >= Build.VERSION_CODES.O
                ? new Notification.Builder(this, CHANNEL_TIMER)
                : new Notification.Builder(this);

        builder.setSmallIcon(android.R.drawable.ic_lock_idle_alarm)
                .setContentTitle(title)
                .setContentText(text)
                .setContentIntent(openPi)
                .setOngoing(running || locked)
                .setOnlyAlertOnce(true)
                .setShowWhen(false);

        if (!locked) {
            Intent toggleIntent = new Intent(this, MainActivity.class);
            toggleIntent.setAction(ACTION_TOGGLE_PAUSE);
            toggleIntent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_CLEAR_TOP);
            PendingIntent togglePi = PendingIntent.getActivity(this, 1, toggleIntent, pendingFlags);

            Intent skipIntent = new Intent(this, MainActivity.class);
            skipIntent.setAction(ACTION_SKIP_PHASE);
            skipIntent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_CLEAR_TOP);
            PendingIntent skipPi = PendingIntent.getActivity(this, 2, skipIntent, pendingFlags);

            builder.addAction(0, running ? "Pause" : "Resume", togglePi)
                    .addAction(0, "Skip", skipPi);
        } else {
            Intent emergencyIntent = new Intent(this, MainActivity.class);
            emergencyIntent.setAction(ACTION_EMERGENCY_EXIT);
            emergencyIntent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_CLEAR_TOP);
            PendingIntent emergencyPi = PendingIntent.getActivity(this, 3, emergencyIntent, pendingFlags);

            builder.addAction(0, "Emergency Exit", emergencyPi);
        }

        return builder.build();
    }

    private void showAlert(String title, String text) {
        NotificationManager nm = (NotificationManager) getSystemService(Context.NOTIFICATION_SERVICE);
        if (nm == null) return;

        int pendingFlags = Build.VERSION.SDK_INT >= Build.VERSION_CODES.M
                ? PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE
                : PendingIntent.FLAG_UPDATE_CURRENT;

        Intent openIntent = new Intent(this, MainActivity.class);
        openIntent.addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_CLEAR_TOP);
        PendingIntent openPi = PendingIntent.getActivity(this, 10, openIntent, pendingFlags);

        Notification.Builder builder = Build.VERSION.SDK_INT >= Build.VERSION_CODES.O
                ? new Notification.Builder(this, CHANNEL_ALERTS)
                : new Notification.Builder(this);

        builder.setSmallIcon(android.R.drawable.ic_lock_idle_alarm)
                .setContentTitle(title)
                .setContentText(text)
                .setContentIntent(openPi)
                .setAutoCancel(true)
                .setPriority(Notification.PRIORITY_HIGH);

        nm.notify(NOTIF_ID_ALERT, builder.build());
    }

    private void acquireWakeLock() {
        try {
            if (wakeLock == null) {
                PowerManager pm = (PowerManager) getSystemService(Context.POWER_SERVICE);
                if (pm != null) {
                    wakeLock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "StudyPaws::TimerLock");
                    wakeLock.setReferenceCounted(false);
                }
            }
            if (wakeLock != null && !wakeLock.isHeld()) {
                wakeLock.acquire(4 * 60 * 60 * 1000L);
            }
        } catch (Throwable ignored) {}
    }

    private void releaseWakeLock() {
        try {
            if (wakeLock != null && wakeLock.isHeld()) {
                wakeLock.release();
            }
        } catch (Throwable ignored) {}
    }

    @Override
    public void onDestroy() {
        breakHandler.removeCallbacks(breakReturnRunnable);
        releaseWakeLock();
        super.onDestroy();
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }
}
