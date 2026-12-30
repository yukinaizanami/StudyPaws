package com.studypaws.focus;

import android.Manifest;
import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.ActivityNotFoundException;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.VibrationEffect;
import android.os.Vibrator;
import android.view.View;
import android.view.Window;
import android.view.WindowManager;
import android.webkit.JavascriptInterface;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Toast;

public class MainActivity extends Activity {
    private static final int REQ_FILE_CHOOSER = 2001;
    private static final int REQ_NOTIF_PERM = 2002;
    private static final String PREFS_NAME = "studypaws_state";
    private static final String KEY_BACKUP = "app_state_json";

    private WebView webView;
    private ValueCallback<Uri[]> filePathCallback;
    private volatile boolean focusLocked = false;
    private volatile boolean lockTaskAttempted = false;
    private volatile boolean pendingEmergencyExit = false;
    private volatile String pendingServiceAction = null;
    private volatile boolean pageLoaded = false;
    private int backTapCount = 0;
    private long lastBackTapMs = 0L;
    private static final int BACK_TAPS_FOR_EMERGENCY = 5;
    private static final long BACK_TAP_WINDOW_MS = 2500L;

    @SuppressLint({"SetJavaScriptEnabled", "AddJavascriptInterface"})
    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);

        StudyTimerService.ensureChannels(this);

        if (Build.VERSION.SDK_INT >= 33) {
            if (checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
                requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS}, REQ_NOTIF_PERM);
            }
        }

        Window window = getWindow();
        window.addFlags(WindowManager.LayoutParams.FLAG_DRAWS_SYSTEM_BAR_BACKGROUNDS);
        window.setStatusBarColor(Color.parseColor("#0F1020"));
        window.setNavigationBarColor(Color.parseColor("#0F1020"));

        webView = new WebView(this);
        webView.setBackgroundColor(Color.parseColor("#0F1020"));
        webView.setLayerType(View.LAYER_TYPE_HARDWARE, null);
        webView.setOverScrollMode(View.OVER_SCROLL_NEVER);

        WebSettings settings = webView.getSettings();
        settings.setJavaScriptEnabled(true);
        settings.setDomStorageEnabled(true);
        settings.setDatabaseEnabled(true);
        settings.setMediaPlaybackRequiresUserGesture(false);
        settings.setAllowFileAccess(true);
        settings.setAllowContentAccess(true);
        settings.setCacheMode(WebSettings.LOAD_DEFAULT);
        settings.setTextZoom(100);
        settings.setSupportZoom(false);
        settings.setBuiltInZoomControls(false);
        settings.setDisplayZoomControls(false);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.LOLLIPOP) {
            settings.setMixedContentMode(WebSettings.MIXED_CONTENT_COMPATIBILITY_MODE);
        }

        webView.addJavascriptInterface(new StudyPawsBridge(this), "StudyPawsNative");

        webView.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                String url = request.getUrl().toString();
                if (url.startsWith("file://") || url.equals("about:blank")) {
                    return false;
                }
                // Allow embedded YouTube / YT Music iframes inside WebView
                if (!request.isForMainFrame()) {
                    return false;
                }
                String lower = url.toLowerCase();
                if (lower.startsWith("https://www.youtube-nocookie.com/embed/") || lower.startsWith("https://www.youtube.com/embed/")) {
                    return false;
                }
                openExternalUrl(url);
                return true;
            }

            @Override
            public void onPageFinished(WebView view, String url) {
                super.onPageFinished(view, url);
                pageLoaded = true;
                if (pendingEmergencyExit) {
                    pendingEmergencyExit = false;
                    pendingServiceAction = null;
                    view.evaluateJavascript("window.spNativeAction && window.spNativeAction('emergencyExit')", null);
                } else if (pendingServiceAction != null) {
                    final String act = pendingServiceAction;
                    pendingServiceAction = null;
                    view.evaluateJavascript("window.spNativeAction && window.spNativeAction('" + act + "')", null);
                }
            }
        });

        webView.setWebChromeClient(new WebChromeClient() {
            @Override
            public boolean onShowFileChooser(
                    WebView view,
                    ValueCallback<Uri[]> callback,
                    FileChooserParams params
            ) {
                if (filePathCallback != null) {
                    filePathCallback.onReceiveValue(null);
                }
                filePathCallback = callback;
                boolean imagesOnly = false;
                try {
                    String[] accepts = params != null ? params.getAcceptTypes() : null;
                    if (accepts != null && accepts.length == 1 && accepts[0] != null && accepts[0].startsWith("image/")) {
                        imagesOnly = true;
                    }
                } catch (Throwable ignored) {}
                Intent intent = new Intent(Intent.ACTION_GET_CONTENT);
                intent.addCategory(Intent.CATEGORY_OPENABLE);
                intent.setType(imagesOnly ? "image/*" : "*/*");
                try {
                    startActivityForResult(
                            Intent.createChooser(intent, imagesOnly ? "Choose Image" : "Share Study Material"),
                            REQ_FILE_CHOOSER
                    );
                } catch (ActivityNotFoundException e) {
                    filePathCallback = null;
                    Toast.makeText(MainActivity.this, "No image picker available", Toast.LENGTH_SHORT).show();
                    return false;
                }
                return true;
            }
        });

        setContentView(webView);
        webView.loadUrl("file:///android_asset/www/index.html");
        handleServiceAction(getIntent());
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        handleServiceAction(intent);
    }

    private void handleServiceAction(Intent intent) {
        if (intent == null || intent.getAction() == null || webView == null) return;
        String action = intent.getAction();
        if (StudyTimerService.ACTION_TOGGLE_PAUSE.equals(action)) {
            if (!pageLoaded) {
                pendingServiceAction = "toggle";
                return;
            }
            webView.post(new Runnable() {
                @Override
                public void run() {
                    if (webView != null) {
                        webView.evaluateJavascript("window.spNativeAction && window.spNativeAction('toggle')", null);
                    }
                }
            });
        } else if (StudyTimerService.ACTION_SKIP_PHASE.equals(action)) {
            if (!pageLoaded) {
                pendingServiceAction = "skip";
                return;
            }
            webView.post(new Runnable() {
                @Override
                public void run() {
                    if (webView != null) {
                        webView.evaluateJavascript("window.spNativeAction && window.spNativeAction('skip')", null);
                    }
                }
            });
        } else if (StudyTimerService.ACTION_BREAK_OVER.equals(action)) {
            if (!pageLoaded) {
                pendingServiceAction = "breakOver";
                return;
            }
            webView.post(new Runnable() {
                @Override
                public void run() {
                    if (webView != null) {
                        webView.evaluateJavascript("window.spNativeAction && window.spNativeAction('breakOver')", null);
                    }
                }
            });
        } else if (StudyTimerService.ACTION_EMERGENCY_EXIT.equals(action)) {
            performEmergencyExit(true, true);
        }
    }

    private void performEmergencyExit(final boolean minimizeApp, final boolean notifyWebView) {
        focusLocked = false;
        lockTaskAttempted = false;
        backTapCount = 0;
        lastBackTapMs = 0L;
        if (notifyWebView) {
            pendingEmergencyExit = true;
        }
        try {
            Intent stopIntent = new Intent(this, StudyTimerService.class);
            stopIntent.setAction(StudyTimerService.ACTION_STOP);
            startService(stopIntent);
        } catch (Throwable ignored) {}
        runOnUiThread(new Runnable() {
            @Override
            public void run() {
                try {
                    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.LOLLIPOP) {
                        stopLockTask();
                    }
                } catch (Throwable ignored) {}
                try {
                    getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
                } catch (Throwable ignored) {}
                if (notifyWebView && webView != null && pageLoaded) {
                    pendingEmergencyExit = false;
                    webView.evaluateJavascript("window.spNativeAction && window.spNativeAction('emergencyExit')", null);
                }
                Toast.makeText(MainActivity.this, "Emergency exit complete — Focus Lock released", Toast.LENGTH_SHORT).show();
                if (minimizeApp) {
                    moveTaskToBack(true);
                }
            }
        });
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode == REQ_FILE_CHOOSER) {
            if (filePathCallback == null) return;
            Uri[] results = null;
            if (resultCode == Activity.RESULT_OK && data != null && data.getData() != null) {
                results = new Uri[]{data.getData()};
            }
            filePathCallback.onReceiveValue(results);
            filePathCallback = null;
        }
    }

    @Override
    protected void onResume() {
        super.onResume();
        if (webView != null) {
            webView.onResume();
            webView.evaluateJavascript("window.spNativeAction && window.spNativeAction('sync')", null);
        }
    }

    @Override
    protected void onUserLeaveHint() {
        super.onUserLeaveHint();
        if (focusLocked) {
            try {
                Intent refocus = new Intent(this, MainActivity.class);
                refocus.addFlags(Intent.FLAG_ACTIVITY_REORDER_TO_FRONT | Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_NEW_TASK);
                startActivity(refocus);
            } catch (Throwable ignored) {}
            try {
                Intent alert = new Intent(this, StudyTimerService.class);
                alert.setAction(StudyTimerService.ACTION_ALERT);
                alert.putExtra(StudyTimerService.EXTRA_TITLE, "🔒 Focus Lock Active!");
                alert.putExtra(StudyTimerService.EXTRA_TEXT, "Stay in StudyPaws until your break starts.");
                startService(alert);
            } catch (Throwable ignored) {}
            Toast.makeText(this, "🔒 Focus Lock active until break time!", Toast.LENGTH_SHORT).show();
        }
    }

    @Override
    public void onBackPressed() {
        if (focusLocked) {
            long now = System.currentTimeMillis();
            if (now - lastBackTapMs > BACK_TAP_WINDOW_MS) {
                backTapCount = 1;
            } else {
                backTapCount++;
            }
            lastBackTapMs = now;
            if (backTapCount >= BACK_TAPS_FOR_EMERGENCY) {
                performEmergencyExit(true, true);
                return;
            }
            int remaining = BACK_TAPS_FOR_EMERGENCY - backTapCount;
            Toast.makeText(
                    this,
                    "🔒 Locked until break • Tap Back " + remaining + " more time" + (remaining == 1 ? "" : "s") + " for Emergency Exit",
                    Toast.LENGTH_SHORT
            ).show();
            if (webView != null) {
                webView.evaluateJavascript("window.spNativeAction && window.spNativeAction('backBlocked')", null);
            }
            return;
        }
        backTapCount = 0;
        if (webView != null) {
            webView.evaluateJavascript(
                    "(window.spHandleBack && window.spHandleBack()) ? 'handled' : 'exit'",
                    new ValueCallback<String>() {
                        @Override
                        public void onReceiveValue(String value) {
                            if (!"\"handled\"".equals(value)) {
                                moveTaskToBack(true);
                            }
                        }
                    }
            );
        } else {
            super.onBackPressed();
        }
    }

    @Override
    protected void onDestroy() {
        if (webView != null) {
            webView.destroy();
            webView = null;
        }
        super.onDestroy();
    }

    private void openExternalUrl(String url) {
        try {
            Intent intent = new Intent(Intent.ACTION_VIEW, Uri.parse(url));
            intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
            startActivity(intent);
        } catch (Throwable t) {
            Toast.makeText(this, "Could not open link", Toast.LENGTH_SHORT).show();
        }
    }

    public class StudyPawsBridge {
        private final Context ctx;

        StudyPawsBridge(Context ctx) {
            this.ctx = ctx;
        }

        @JavascriptInterface
        public boolean isNativeApp() {
            return true;
        }

        @JavascriptInterface
        public void updateTimerNotification(String title, String text, boolean running) {
            updateTimerNotificationLocked(title, text, running, focusLocked);
        }

        @JavascriptInterface
        public void updateTimerNotificationLocked(String title, String text, boolean running, boolean locked) {
            try {
                Intent i = new Intent(ctx, StudyTimerService.class);
                i.setAction(StudyTimerService.ACTION_UPDATE);
                i.putExtra(StudyTimerService.EXTRA_TITLE, title);
                i.putExtra(StudyTimerService.EXTRA_TEXT, text);
                i.putExtra(StudyTimerService.EXTRA_RUNNING, running);
                i.putExtra(StudyTimerService.EXTRA_LOCKED, locked);
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    ctx.startForegroundService(i);
                } else {
                    ctx.startService(i);
                }
            } catch (Throwable ignored) {}
        }

        @JavascriptInterface
        public void setFocusLock(final boolean locked) {
            focusLocked = locked;
            if (!locked) {
                backTapCount = 0;
                lastBackTapMs = 0L;
            }
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    try {
                        if (locked) {
                            if (!lockTaskAttempted && Build.VERSION.SDK_INT >= Build.VERSION_CODES.LOLLIPOP) {
                                lockTaskAttempted = true;
                                startLockTask();
                            }
                            getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
                        } else {
                            lockTaskAttempted = false;
                            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.LOLLIPOP) {
                                stopLockTask();
                            }
                        }
                    } catch (Throwable ignored) {}
                }
            });
        }

        @JavascriptInterface
        public boolean isFocusLocked() {
            return focusLocked;
        }

        @JavascriptInterface
        public void emergencyExit(final boolean minimizeApp) {
            performEmergencyExit(minimizeApp, false);
        }

        @JavascriptInterface
        public boolean consumePendingEmergencyExit() {
            if (pendingEmergencyExit) {
                pendingEmergencyExit = false;
                return true;
            }
            return false;
        }

        @JavascriptInterface
        public void stopTimerNotification() {
            try {
                Intent i = new Intent(ctx, StudyTimerService.class);
                i.setAction(StudyTimerService.ACTION_STOP);
                ctx.startService(i);
            } catch (Throwable ignored) {}
        }

        @JavascriptInterface
        public void notifyPhaseComplete(String title, String text) {
            try {
                Intent i = new Intent(ctx, StudyTimerService.class);
                i.setAction(StudyTimerService.ACTION_ALERT);
                i.putExtra(StudyTimerService.EXTRA_TITLE, title);
                i.putExtra(StudyTimerService.EXTRA_TEXT, text);
                ctx.startService(i);
            } catch (Throwable ignored) {}
            vibratePattern("complete");
        }

        @JavascriptInterface
        public void vibrate(int ms) {
            try {
                Vibrator v = (Vibrator) ctx.getSystemService(Context.VIBRATOR_SERVICE);
                if (v == null || !v.hasVibrator()) return;
                long dur = Math.max(10, Math.min(ms, 400));
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    v.vibrate(VibrationEffect.createOneShot(dur, VibrationEffect.DEFAULT_AMPLITUDE));
                } else {
                    v.vibrate(dur);
                }
            } catch (Throwable ignored) {}
        }

        @JavascriptInterface
        public void vibratePattern(String kind) {
            try {
                Vibrator v = (Vibrator) ctx.getSystemService(Context.VIBRATOR_SERVICE);
                if (v == null || !v.hasVibrator()) return;
                long[] pat;
                if ("complete".equals(kind)) {
                    pat = new long[]{0, 90, 80, 130, 80, 180};
                } else if ("pet".equals(kind)) {
                    pat = new long[]{0, 28, 45, 22};
                } else {
                    pat = new long[]{0, 35};
                }
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    v.vibrate(VibrationEffect.createWaveform(pat, -1));
                } else {
                    v.vibrate(pat, -1);
                }
            } catch (Throwable ignored) {}
        }

        @JavascriptInterface
        public void setKeepScreenOn(final boolean keepOn) {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    if (keepOn) {
                        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
                    } else {
                        getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
                    }
                }
            });
        }

        @JavascriptInterface
        public void scheduleBreakReturn(long endTimeMs) {
            try {
                Intent i = new Intent(ctx, StudyTimerService.class);
                if (endTimeMs > System.currentTimeMillis()) {
                    i.setAction(StudyTimerService.ACTION_SCHEDULE_BREAK);
                    i.putExtra(StudyTimerService.EXTRA_END_TIME_MS, endTimeMs);
                    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                        ctx.startForegroundService(i);
                    } else {
                        ctx.startService(i);
                    }
                } else {
                    i.setAction(StudyTimerService.ACTION_CANCEL_BREAK);
                    ctx.startService(i);
                }
            } catch (Throwable ignored) {}
        }

        @JavascriptInterface
        public void cancelBreakReturn() {
            scheduleBreakReturn(0L);
        }

        @JavascriptInterface
        public void returnToApp() {
            try {
                Intent ui = new Intent(ctx, MainActivity.class);
                ui.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_REORDER_TO_FRONT | Intent.FLAG_ACTIVITY_CLEAR_TOP);
                ctx.startActivity(ui);
            } catch (Throwable ignored) {}
        }

        @JavascriptInterface
        public void setStatusBarColor(final String hex) {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    try {
                        int color = Color.parseColor(hex);
                        getWindow().setStatusBarColor(color);
                        getWindow().setNavigationBarColor(color);
                        if (webView != null) {
                            webView.setBackgroundColor(color);
                        }
                    } catch (Throwable ignored) {}
                }
            });
        }

        @JavascriptInterface
        public void openYtMusic(String url) {
            final String target = (url == null || url.trim().isEmpty()) ? "https://music.youtube.com/" : url.trim();
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    String lower = target.toLowerCase();
                    boolean preferYtApp = (lower.contains("youtube.com") || lower.contains("youtu.be")) && !lower.contains("music.youtube.com");
                    String[] pkgs = preferYtApp
                            ? new String[]{"com.google.android.youtube", "com.google.android.apps.youtube.music"}
                            : new String[]{"com.google.android.apps.youtube.music", "com.google.android.youtube"};
                    for (String pkg : pkgs) {
                        try {
                            Intent appIntent = new Intent(Intent.ACTION_VIEW, Uri.parse(target));
                            appIntent.setPackage(pkg);
                            appIntent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
                            startActivity(appIntent);
                            return;
                        } catch (Throwable ignored) {}
                    }
                    try {
                        Intent launch = getPackageManager().getLaunchIntentForPackage(pkgs[0]);
                        if (launch != null && target.equals("https://music.youtube.com/")) {
                            launch.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
                            startActivity(launch);
                            return;
                        }
                    } catch (Throwable ignored) {}
                    openExternalUrl(target);
                }
            });
        }

        @JavascriptInterface
        public void openExternal(final String url) {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    openExternalUrl(url);
                }
            });
        }

        @JavascriptInterface
        public void shareText(final String text) {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    try {
                        Intent share = new Intent(Intent.ACTION_SEND);
                        share.setType("text/plain");
                        share.putExtra(Intent.EXTRA_TEXT, text);
                        startActivity(Intent.createChooser(share, "Share from StudyPaws"));
                    } catch (Throwable t) {
                        Toast.makeText(ctx, "Unable to share", Toast.LENGTH_SHORT).show();
                    }
                }
            });
        }

        @JavascriptInterface
        public void saveBackup(String json) {
            try {
                SharedPreferences prefs = ctx.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE);
                prefs.edit().putString(KEY_BACKUP, json).apply();
            } catch (Throwable ignored) {}
        }

        @JavascriptInterface
        public String loadBackup() {
            try {
                SharedPreferences prefs = ctx.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE);
                return prefs.getString(KEY_BACKUP, "");
            } catch (Throwable ignored) {
                return "";
            }
        }
    }
}
