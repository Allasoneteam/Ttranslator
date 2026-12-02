package io.github.allasoneteam.ttranslator;

import android.app.Activity;
import android.app.ActivityManager;
import android.content.ActivityNotFoundException;
import android.content.Intent;
import android.content.pm.ApplicationInfo;
import android.content.pm.PackageInfo;
import android.content.pm.PackageManager;
import android.database.Cursor;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.provider.OpenableColumns;
import android.util.Base64;
import android.util.Log;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;
import android.webkit.ConsoleMessage;
import android.webkit.CookieManager;
import android.webkit.JavascriptInterface;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Button;
import android.window.OnBackInvokedDispatcher;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.TextView;

import org.json.JSONException;
import org.json.JSONObject;

import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * The window of Ttranslator on Android: the page of the launcher (ui/index.html, the same as on a computer) in a WebView.
 *
 * The page gets the functions of the app window of the computer version (source/window, ttranslator-window):
 * ttwSaveFile — the system's "Save as" (here: the Android file picker; 1.5: with "base64" as the 6th argument — the bytes
 * of a binary file, .docx or .odt), ttwKeepScreenOn(on) (1.5) — the screen stays on during long work, ttwOpenExternal
 * — a link in the browser or
 * the mail app, ttwClose — close the window. They are put into the page before its own scripts run (the page decides
 * at start whether it is in the app window: OWN_WINDOW), as ttranslator-window does it with webview's init script.
 */
public class MainActivity extends Activity {
    private static final int REQ_OPEN = 1, REQ_SAVE = 2, REQ_NOTIFY = 3, REQ_MIC = 4;
    /** 1.4: the page asked for the microphone (🎤) while Android asks the user — answered in onRequestPermissionsResult. */
    private android.webkit.PermissionRequest micRequest;

    /**
     * The window functions over the bridge object TtwAndroid. Every call returns a Promise, as with ttranslator-window;
     * the app answers with __ttwDone(id, result).
     */
    private static final String WINDOW_FUNCTIONS = "<script>/* Ttranslator for Android: the functions of the app window */\n"
        + "(function () {\n"
        + "  var B = window.TtwAndroid; if (!B) return;\n"
        + "  window.ttwPlatform = 'android';\n"
        + "  window.ttwSaveBase64 = true;\n"
        + "  var seq = 0, wait = {};\n"
        + "  window.__ttwDone = function (id, r) { var f = wait[id]; delete wait[id]; if (f) f(r || {}); };\n"
        + "  function call(fn) { return new Promise(function (res, rej) { var id = ++seq;\n"
        + "    wait[id] = function (r) { if (r.error) rej(new Error(r.error)); else res(r); };\n"
        + "    try { fn(id); } catch (e) { delete wait[id]; rej(e); } }); }\n"
        + "  window.ttwSaveFile = function (name, text, ext, title, label, enc) { return call(function (id) {\n"
        + "    var a = [id, String(name || ''), String(text == null ? '' : text), String(ext || ''), String(label || '')];\n"
        + "    if (enc === 'base64') B.saveFileBase64(a[0], a[1], a[2], a[3], a[4]); else B.saveFile(a[0], a[1], a[2], a[3], a[4]); }); };\n"
        + "  window.ttwOpenExternal = function (url) { return call(function (id) { B.openExternal(id, String(url)); }); };\n"
        + "  window.ttwClose = function () { return call(function (id) { B.close(id); }); };\n"
        + "  window.ttwKeepScreenOn = function (on) { B.keepScreenOn(!!on); };\n"
        + "})();\n</script>\n";

    private final Handler ui = new Handler(Looper.getMainLooper());
    private final ExecutorService work = Executors.newCachedThreadPool();
    private Launcher launcher;
    private FrameLayout root;
    private WebView web;
    private LinearLayout overlay;
    private TextView overlayText;
    private Button retryBtn;
    private String lang = "en";
    private boolean pageShown, starting, resumed;

    private ValueCallback<Uri[]> openCallback;
    /** text from another app (selected text → «Ttranslator», or «Поделиться»), until the page can take it */
    private String pendingText;
    private int saveId;
    /** the bytes of the file the page saves, until the user picks where (onActivityResult) */
    private byte[] saveData;

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        launcher = new Launcher(this);
        lang = launcher.uiLanguage();
        logDevice();
        if ((getApplicationInfo().flags & ApplicationInfo.FLAG_DEBUGGABLE) != 0) {
            WebView.setWebContentsDebuggingEnabled(true); // test APK: the CI checks the page over the DevTools protocol
        }

        root = new FrameLayout(this);
        root.setBackgroundColor(Color.parseColor("#f5f4ef"));
        root.setOnApplyWindowInsetsListener((v, in) -> {
            // the page is laid out between the system bars, the display cutout and the keyboard
            int l, t, r, b;
            if (Build.VERSION.SDK_INT >= 30) {
                android.graphics.Insets i = in.getInsets(WindowInsets.Type.systemBars()
                    | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                l = i.left; t = i.top; r = i.right; b = i.bottom;
            } else {
                l = in.getSystemWindowInsetLeft(); t = in.getSystemWindowInsetTop();
                r = in.getSystemWindowInsetRight(); b = in.getSystemWindowInsetBottom();
            }
            v.setPadding(l, t, r, b);
            return in;
        });

        web = new WebView(this);
        setUpWebView(web);
        root.addView(web, new FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        overlay = new LinearLayout(this);
        overlay.setOrientation(LinearLayout.VERTICAL);
        overlay.setGravity(Gravity.CENTER);
        overlay.setBackgroundColor(Color.parseColor("#f5f4ef"));
        overlayText = new TextView(this);
        overlayText.setTextColor(Color.parseColor("#1f1e1c"));
        overlayText.setTextSize(17);
        overlayText.setGravity(Gravity.CENTER);
        overlayText.setPadding(48, 24, 48, 24);
        retryBtn = new Button(this);
        retryBtn.setText(Texts.retry(lang));
        retryBtn.setVisibility(View.GONE);
        retryBtn.setOnClickListener(v -> start());
        overlay.addView(overlayText);
        overlay.addView(retryBtn);
        root.addView(overlay, new FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        setContentView(root);
        takeText(getIntent());
        // «Назад» of the phone: Android 13+ (and from 16 the only way) through the callback, older ones onBackPressed
        if (Build.VERSION.SDK_INT >= 33) {
            getOnBackInvokedDispatcher().registerOnBackInvokedCallback(OnBackInvokedDispatcher.PRIORITY_DEFAULT, this::back);
        }
        start();
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        takeText(intent);
    }

    /** Text sent from another app: into the field of the page, which translates it (ttwSetText). */
    private void takeText(Intent intent) {
        if (intent == null) return;
        CharSequence t = null;
        if (Intent.ACTION_PROCESS_TEXT.equals(intent.getAction())) t = intent.getCharSequenceExtra(Intent.EXTRA_PROCESS_TEXT);
        else if (Intent.ACTION_SEND.equals(intent.getAction())) t = intent.getCharSequenceExtra(Intent.EXTRA_TEXT);
        if (t == null || t.toString().trim().isEmpty()) return;
        pendingText = t.toString();
        intent.setAction(Intent.ACTION_MAIN); // a later re-creation of the window does not take it again
        launcher.log("text from another app: " + pendingText.length() + " characters");
        if (pageShown) giveText();
    }

    private void giveText() {
        if (pendingText == null || web == null) return;
        String js = "(function () { try { return !!(window.ttwSetText && window.ttwSetText(" + JSONObject.quote(pendingText) + ")); } catch (e) { return false; } })()";
        pendingText = null;
        web.evaluateJavascript(js, null);
    }

    @Override
    public void onBackPressed() {
        back();
    }

    /**
     * «Назад»: the page first closes what is open (a menu, a pane such as «Настройки», the welcome window: ttwBack);
     * with nothing to close the app goes to the background — the launcher and the loaded model stay.
     */
    private void back() {
        if (web == null || !pageShown) {
            moveTaskToBack(true);
            return;
        }
        web.evaluateJavascript("(function () { try { return !!(window.ttwBack && window.ttwBack()); } catch (e) { return false; } })()",
            v -> {
                if (!"true".equals(v)) moveTaskToBack(true);
            });
    }

    private void setUpWebView(WebView w) {
        WebSettings s = w.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true); // the page keeps the chosen languages and styles in localStorage
        s.setMediaPlaybackRequiresUserGesture(false); // reading aloud plays phrase after phrase
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(true); // files picked for import are content:// addresses
        s.setSupportMultipleWindows(false);
        s.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
        w.addJavascriptInterface(new Bridge(), "TtwAndroid");
        w.setWebViewClient(new Client());
        w.setWebChromeClient(new Chrome());
    }

    /** Starts the launcher (if none answers yet) off the main thread, then opens its page. */
    private void start() {
        if (starting) return;
        starting = true;
        showOverlay(Texts.starting(lang), false);
        work.execute(() -> {
            try {
                launcher.ensureRunning();
                ui.post(() -> {
                    starting = false;
                    lang = launcher.uiLanguage();
                    PackageInfo wv = WebView.getCurrentWebViewPackage();
                    int major = webViewMajor(wv);
                    if (major > 0 && major < MIN_WEBVIEW) {
                        // the page's script needs Chromium 80+ (the operator ??): with an older WebView it does not run
                        launcher.log("WebView " + wv.versionName + " is too old");
                        showOverlay(Texts.oldWebView(lang, wv.versionName), false);
                        retryBtn.setText(Texts.openPlay(lang));
                        retryBtn.setVisibility(View.VISIBLE);
                        retryBtn.setOnClickListener(v -> openPlay(wv.packageName));
                        return;
                    }
                    openPage();
                });
            } catch (IOException e) {
                launcher.log("start failed: " + e.getMessage());
                ui.post(() -> {
                    starting = false;
                    showOverlay(Texts.failed(lang) + "\n" + e.getMessage(), true);
                });
            }
        });
    }

    /**
     * Opens the launcher's page with the access key in a cookie (the launcher answers nothing without it). A cookie
     * of 127.0.0.1 goes to every port of it: the window only ever talks to our launcher.
     */
    private void openPage() {
        CookieManager cm = CookieManager.getInstance();
        cm.setAcceptCookie(true);
        cm.setCookie(Launcher.url(), Launcher.ACCESS_COOKIE + "=" + Launcher.accessKey() + "; Path=/; HttpOnly; SameSite=Strict",
            ok -> {
                cm.flush();
                if (web != null) web.loadUrl(Launcher.url());
            });
    }

    private void showOverlay(String text, boolean retry) {
        overlayText.setText(text);
        retryBtn.setText(Texts.retry(lang));
        retryBtn.setOnClickListener(v -> start());
        retryBtn.setVisibility(retry ? View.VISIBLE : View.GONE);
        overlay.setVisibility(View.VISIBLE);
    }

    /** The oldest WebView (Chromium) the page's script runs in. */
    private static final int MIN_WEBVIEW = 80;

    private static int webViewMajor(PackageInfo wv) {
        if (wv == null || wv.versionName == null) return 0;
        try {
            return Integer.parseInt(wv.versionName.split("\\.")[0]);
        } catch (NumberFormatException e) {
            return 0;
        }
    }

    private void openPlay(String pkg) {
        try {
            openOutside("market://details?id=" + pkg);
        } catch (ActivityNotFoundException e) {
            try {
                openOutside("https://play.google.com/store/apps/details?id=" + pkg);
            } catch (ActivityNotFoundException e2) {
                launcher.log("no app to open Google Play");
            }
        }
    }

    @Override
    protected void onResume() {
        super.onResume();
        resumed = true;
        web.onResume();
        if (!pageShown || starting) return;
        // back after a long while: the launcher may have ended (no window for a while, or Android stopped it)
        work.execute(() -> {
            if (!Launcher.alive()) {
                launcher.log("the launcher does not answer after a pause: starting it again");
                ui.post(() -> {
                    pageShown = false;
                    start();
                });
            }
        });
    }

    @Override
    protected void onPause() {
        resumed = false;
        web.onPause();
        super.onPause();
    }

    @Override
    public void onTrimMemory(int level) {
        super.onTrimMemory(level);
        launcher.log("onTrimMemory " + level + (resumed ? " (in front)" : " (in the background)") + ", " + memInfo());
    }

    @Override
    protected void onDestroy() {
        launcher.log("window closed" + (isFinishing() ? "" : " by the system"));
        if (web != null) {
            root.removeView(web);
            web.destroy();
        }
        work.shutdown();
        super.onDestroy();
    }

    // ------------------------------------------------------------ the page

    private static boolean isOurs(Uri u) {
        return u != null && "http".equals(u.getScheme()) && ("127.0.0.1".equals(u.getHost()) || "localhost".equals(u.getHost()))
            && u.getPort() == Launcher.port();
    }

    private class Client extends WebViewClient {
        @Override
        public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest req) {
            Uri u = req.getUrl();
            String p = u.getPath();
            if (isOurs(u) && "POST".equals(req.getMethod()) && startsWork(p)) {
                // a download or a translation begins: the notification keeps the app running in the background
                WorkService.begin(getApplicationContext());
                ui.post(MainActivity.this::askNotifications);
            }
            if (req.isForMainFrame() && "GET".equals(req.getMethod()) && isOurs(u)
                && (p == null || p.isEmpty() || "/".equals(p) || "/index.html".equals(p))) {
                return pageWithWindowFunctions(u);
            }
            return null;
        }

        @Override
        public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest req) {
            if (isOurs(req.getUrl())) return false;
            try {
                openOutside(req.getUrl().toString()); // other sites and mail addresses: not inside the window
            } catch (ActivityNotFoundException e) {
                launcher.log("no app for " + req.getUrl());
            }
            return true;
        }

        @Override
        public void onPageFinished(WebView view, String url) {
            if (isOurs(Uri.parse(url))) {
                pageShown = true;
                overlay.setVisibility(View.GONE);
                matchBars();
                giveText();
            }
        }

        @Override
        public void onReceivedError(WebView view, WebResourceRequest req, WebResourceError err) {
            if (req.isForMainFrame()) {
                launcher.log("page error: " + err.getDescription());
                pageShown = false;
                showOverlay(Texts.failed(lang) + "\n" + err.getDescription(), true);
            }
        }

        @Override
        public boolean onRenderProcessGone(WebView view, RenderProcessGoneDetail detail) {
            // the page's process ended (Android needed its memory): a new WebView, the launcher keeps running
            launcher.log("the page's process ended" + (detail.didCrash() ? " (crash)" : " (memory)") + ", " + memInfo());
            root.removeView(view);
            view.destroy();
            web = new WebView(MainActivity.this);
            setUpWebView(web);
            root.addView(web, 0, new FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
            pageShown = false;
            start();
            return true;
        }
    }

    /**
     * Requests of the page that start work the notification is for: a download (the first start, a model chosen in the
     * menu, a voice) or the engine (a translation, a question, the test).
     */
    private static boolean startsWork(String p) {
        // 1.3: /api/vision — the download of the picture file of the model (mmproj) and the engine restart with it
        return p != null && (p.equals("/api/setup") || p.equals("/api/model") || p.equals("/api/voice") || p.equals("/api/vision")
            || p.startsWith("/v1/"));
    }

    /** Android 13+: may the notification be shown? Asked once, at the first work (without it the work runs all the same). */
    private void askNotifications() {
        if (Build.VERSION.SDK_INT < 33 || checkSelfPermission(android.Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED) return;
        android.content.SharedPreferences prefs = getSharedPreferences("app", MODE_PRIVATE);
        if (prefs.getBoolean("notificationsAsked", false)) return;
        prefs.edit().putBoolean("notificationsAsked", true).apply();
        requestPermissions(new String[]{android.Manifest.permission.POST_NOTIFICATIONS}, REQ_NOTIFY);
    }

    /** The launcher's index.html with the window functions put in before the page's own scripts. */
    private WebResourceResponse pageWithWindowFunctions(Uri u) {
        try {
            String path = u.getEncodedPath() == null ? "" : u.getEncodedPath().replaceFirst("^/", "");
            if (u.getEncodedQuery() != null) path += "?" + u.getEncodedQuery();
            HttpURLConnection c = Launcher.open(path);
            c.setConnectTimeout(3000);
            c.setReadTimeout(15000);
            try {
                if (c.getResponseCode() != 200) return null;
                String html = Launcher.readAll(c.getInputStream());
                int i = html.indexOf("<head>");
                html = i >= 0 ? html.substring(0, i + 6) + "\n" + WINDOW_FUNCTIONS + html.substring(i + 6) : WINDOW_FUNCTIONS + html;
                Map<String, String> headers = new HashMap<>();
                headers.put("Cache-Control", "no-store");
                return new WebResourceResponse("text/html", "utf-8", 200, "OK", headers,
                    new ByteArrayInputStream(html.getBytes(StandardCharsets.UTF_8)));
            } finally {
                c.disconnect();
            }
        } catch (IOException e) {
            launcher.log("page: " + e.getMessage());
            return null; // the WebView asks the launcher itself: the page then works as in a browser tab
        }
    }

    /** The colour of the system bars follows the theme of the page (light or dark). */
    private void matchBars() {
        web.evaluateJavascript("document.documentElement.getAttribute('data-theme')", v -> {
            boolean dark = v != null && v.contains("dark");
            int bg = Color.parseColor(dark ? "#1c1b1a" : "#f5f4ef");
            root.setBackgroundColor(bg);
            getWindow().setStatusBarColor(bg);
            getWindow().setNavigationBarColor(bg);
            if (Build.VERSION.SDK_INT >= 30) {
                WindowInsetsController ic = getWindow().getInsetsController();
                if (ic != null) {
                    int light = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS | WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
                    ic.setSystemBarsAppearance(dark ? 0 : light, light);
                }
            }
        });
    }

    private class Chrome extends WebChromeClient {
        @Override
        public boolean onShowFileChooser(WebView view, ValueCallback<Uri[]> cb, FileChooserParams params) {
            // import of glossaries and saved translations: the system's file picker (all files: .tsv is often unknown)
            if (openCallback != null) openCallback.onReceiveValue(null);
            openCallback = cb;
            Intent i = new Intent(Intent.ACTION_OPEN_DOCUMENT);
            i.addCategory(Intent.CATEGORY_OPENABLE);
            i.setType("*/*");
            try {
                startActivityForResult(i, REQ_OPEN);
            } catch (ActivityNotFoundException e) {
                openCallback = null;
                cb.onReceiveValue(null);
            }
            return true;
        }

        /** 1.4: the microphone for dictation — only for our page and only the sound; Android asks the user once. */
        @Override
        public void onPermissionRequest(android.webkit.PermissionRequest r) {
            boolean audio = false;
            for (String res : r.getResources()) if (android.webkit.PermissionRequest.RESOURCE_AUDIO_CAPTURE.equals(res)) audio = true;
            if (!audio || !isOurs(r.getOrigin())) { r.deny(); return; }
            if (checkSelfPermission(android.Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED) {
                r.grant(new String[]{android.webkit.PermissionRequest.RESOURCE_AUDIO_CAPTURE});
                return;
            }
            if (micRequest != null) micRequest.deny();
            micRequest = r;
            requestPermissions(new String[]{android.Manifest.permission.RECORD_AUDIO}, REQ_MIC);
        }

        @Override
        public void onPermissionRequestCanceled(android.webkit.PermissionRequest r) {
            if (micRequest == r) micRequest = null;
        }

        @Override
        public boolean onConsoleMessage(ConsoleMessage m) {
            Log.i(Launcher.TAG, "page: " + m.message() + " (" + m.sourceId() + ":" + m.lineNumber() + ")");
            return true;
        }
    }

    @Override
    public void onRequestPermissionsResult(int req, String[] permissions, int[] results) {
        super.onRequestPermissionsResult(req, permissions, results);
        if (req != REQ_MIC || micRequest == null) return;
        android.webkit.PermissionRequest r = micRequest;
        micRequest = null;
        if (results.length > 0 && results[0] == PackageManager.PERMISSION_GRANTED) {
            r.grant(new String[]{android.webkit.PermissionRequest.RESOURCE_AUDIO_CAPTURE});
        } else {
            r.deny();   // the page says where to allow it (Settings → Apps → Ttranslator → Permissions)
        }
    }

    @Override
    protected void onActivityResult(int req, int result, Intent data) {
        super.onActivityResult(req, result, data);
        Uri uri = result == RESULT_OK && data != null ? data.getData() : null;
        if (req == REQ_OPEN && openCallback != null) {
            openCallback.onReceiveValue(uri != null ? new Uri[]{uri} : null);
            openCallback = null;
        } else if (req == REQ_SAVE) {
            final int id = saveId;
            final byte[] bytes = saveData;
            saveData = null;
            if (uri == null || bytes == null) {
                done(id, "{\"cancelled\":true}");
                return;
            }
            work.execute(() -> {
                try (OutputStream out = getContentResolver().openOutputStream(uri, "wt")) {
                    if (out == null) throw new IOException("no file");
                    out.write(bytes);
                    done(id, json("path", displayName(uri)));
                } catch (IOException | SecurityException e) {
                    done(id, json("error", String.valueOf(e.getMessage())));
                }
            });
        }
    }

    /** The type of a saved file for the file picker of Android (it shows and keeps the extension by it). */
    static String mimeOf(String ext) {
        switch (ext) {
            case "txt": return "text/plain";
            case "tsv": return "text/tab-separated-values";
            case "md": return "text/markdown";
            case "docx": return "application/vnd.openxmlformats-officedocument.wordprocessingml.document";
            case "odt": return "application/vnd.oasis.opendocument.text";
            default: return "application/octet-stream";
        }
    }

    private String displayName(Uri uri) {
        try (Cursor c = getContentResolver().query(uri, new String[]{OpenableColumns.DISPLAY_NAME}, null, null, null)) {
            if (c != null && c.moveToFirst()) return c.getString(0);
        } catch (RuntimeException e) {
            // the address below
        }
        return uri.getLastPathSegment();
    }

    private static String json(String key, String value) {
        try {
            return new JSONObject().put(key, value).toString();
        } catch (JSONException e) {
            return "{}";
        }
    }

    /** Answers a window function of the page. */
    private void done(int id, String resultJson) {
        ui.post(() -> {
            if (web != null) web.evaluateJavascript("window.__ttwDone && window.__ttwDone(" + id + "," + resultJson + ")", null);
        });
    }

    private void openOutside(String url) {
        Intent i = new Intent(url.startsWith("mailto:") ? Intent.ACTION_SENDTO : Intent.ACTION_VIEW, Uri.parse(url));
        i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        startActivity(i);
    }

    /** The bridge behind the window functions (called on a thread of the WebView). */
    private class Bridge {
        @JavascriptInterface
        public void saveFile(int id, String name, String text, String ext, String label) {
            save(id, name, text.getBytes(StandardCharsets.UTF_8), ext);
        }

        /** 1.5: a binary file (.docx, .odt); the page passes its bytes as base64. */
        @JavascriptInterface
        public void saveFileBase64(int id, String name, String b64, String ext, String label) {
            byte[] bytes;
            try {
                bytes = Base64.decode(b64, Base64.DEFAULT);
            } catch (IllegalArgumentException e) {
                done(id, json("error", "not base64"));
                return;
            }
            save(id, name, bytes, ext);
        }

        private void save(int id, String name, byte[] bytes, String ext) {
            ui.post(() -> {
                if (saveData != null) done(saveId, "{\"cancelled\":true}"); // only one "Save as" at a time
                saveId = id;
                saveData = bytes;
                Intent i = new Intent(Intent.ACTION_CREATE_DOCUMENT);
                i.addCategory(Intent.CATEGORY_OPENABLE);
                i.setType(mimeOf(ext));
                i.putExtra(Intent.EXTRA_TITLE, name);
                try {
                    startActivityForResult(i, REQ_SAVE);
                } catch (ActivityNotFoundException e) {
                    saveData = null;
                    done(id, json("error", Texts.noApp(lang)));
                }
            });
        }

        @JavascriptInterface
        public void openExternal(int id, String url) {
            ui.post(() -> {
                try {
                    openOutside(url);
                    done(id, "{}");
                } catch (ActivityNotFoundException e) {
                    done(id, json("error", Texts.noApp(lang)));
                }
            });
        }

        /** 1.5: the screen stays on while the page works on a long document (Android would pause the window). */
        @JavascriptInterface
        public void keepScreenOn(boolean on) {
            ui.post(() -> {
                if (on) getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
                else getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
            });
        }

        @JavascriptInterface
        public void close(int id) {
            ui.post(() -> {
                done(id, "{}");
                launcher.log("the page closed the window (Exit)");
                finishAndRemoveTask();
            });
        }
    }

    // ------------------------------------------------------------ for the logs (data/logs/android.log)

    private String memInfo() {
        ActivityManager am = getSystemService(ActivityManager.class);
        ActivityManager.MemoryInfo mi = new ActivityManager.MemoryInfo();
        am.getMemoryInfo(mi);
        return String.format(java.util.Locale.ROOT, "memory: %.1f of %.1f GB free%s", mi.availMem / 1e9, mi.totalMem / 1e9,
            mi.lowMemory ? ", low" : "");
    }

    private void logDevice() {
        String webView = "?";
        PackageInfo wv = WebView.getCurrentWebViewPackage();
        if (wv != null) webView = wv.packageName + " " + wv.versionName;
        launcher.log("start: " + Build.MANUFACTURER + " " + Build.MODEL + ", Android " + Build.VERSION.RELEASE
            + " (API " + Build.VERSION.SDK_INT + "), " + String.join(",", Build.SUPPORTED_ABIS) + ", libraries "
            + launcher.libDir + ", WebView " + webView + ", " + memInfo());
    }
}
