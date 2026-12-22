package org.omnigo;

import android.app.Activity;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.Rect;
import android.os.Build;
import android.os.BatteryManager;
import android.os.PowerManager;
import android.text.Editable;
import android.text.InputType;
import android.text.TextWatcher;
import android.util.LongSparseArray;
import android.view.*;
import android.view.inputmethod.*;
import android.webkit.*;
import android.widget.EditText;
import android.widget.FrameLayout;
import android.widget.PopupWindow;

// UI-thread companion of internal/mobilebridge. The native token is a session
// number, never a pointer. No interface is exposed to document scripts.
public final class OmniBridge {
    private static final LongSparseArray<WebView> pages = new LongSparseArray<>();
    private static final LongSparseArray<PopupWindow> windows = new LongSparseArray<>();
    private static Editor editor;
    private static final View.OnAttachStateChangeListener lifetime = new View.OnAttachStateChangeListener() {
        public void onViewAttachedToWindow(View root) {}
        public void onViewDetachedFromWindow(View root) {
            root.removeOnAttachStateChangeListener(this);
            if (editor != null && editor.getRootView() == root) dismiss();
            for (int i = pages.size() - 1; i >= 0; i--) {
                WebView page = pages.valueAt(i);
                if (((Activity)page.getContext()).getWindow().getDecorView() == root) {
                    long token = pages.keyAt(i);
                    closePage(token, page);
                    event(token, "Activity detached", -1, -1, -1, -1);
                }
            }
        }
    };
    private static native void event(long token, String text, int start, int end, int marked, int limit);

    // This path is independent of the Activity and only uses local objects.
    public static int[] glyph(int codepoint, float size) {
        Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG | Paint.SUBPIXEL_TEXT_FLAG);
        paint.setTextSize(size);
        String text = new String(Character.toChars(codepoint));
        if (!paint.hasGlyph(text)) return null;
        Rect rect = new Rect();
        paint.getTextBounds(text, 0, text.length(), rect);
        rect.inset(-1, -1);
        int w = rect.width(), h = rect.height();
        if (w <= 0 || h <= 0 || w > 1024 || h > 1024) return null;
        Bitmap bitmap = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888);
        new Canvas(bitmap).drawText(text, -rect.left, -rect.top, paint);
        int[] result = new int[4 + w * h];
        result[0] = rect.left;
        result[1] = rect.top;
        result[2] = w;
        result[3] = Math.round(paint.measureText(text) * 64);
        bitmap.getPixels(result, 4, w, 0, 0, w, h);
        bitmap.recycle();
        return result;
    }

    public static void dispatch(Activity activity, String op, long token, String text, int[] args) {
        activity.runOnUiThread(() -> {
            try {
                run(activity, op, token, text, args);
            } catch (RuntimeException failure) {
                event(token, failure.getClass().getSimpleName(), -1, -1, -1, -1);
            }
        });
    }

    private static FrameLayout root(Activity activity) {
        return (FrameLayout) activity.findViewById(android.R.id.content);
    }

    public static int power(Activity activity) {
        BatteryManager battery = activity.getSystemService(BatteryManager.class);
        PowerManager power = activity.getSystemService(PowerManager.class);
        int level = battery.getIntProperty(BatteryManager.BATTERY_PROPERTY_CAPACITY);
        int capacity = level < 0 || level > 100 ? 0 : level + 1;
        return capacity | (battery.isCharging() ? 256 : 0) | (power.isPowerSaveMode() ? 512 : 0);
    }

    private static void run(Activity a, String op, long id, String text, int[] p) {
        if ("input".equals(op) || "create".equals(op)) {
            View decor = a.getWindow().getDecorView();
            decor.removeOnAttachStateChangeListener(lifetime);
            decor.addOnAttachStateChangeListener(lifetime);
        }
        switch (op) {
        case "screen":
            if (p[0] == 0) a.getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
            else a.getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
            return;
        case "share":
            Intent intent = new Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, text);
            a.startActivity(Intent.createChooser(intent, null));
            return;
        case "copy":
            a.getSystemService(ClipboardManager.class).setPrimaryClip(ClipData.newPlainText("", text));
            return;
        case "feedback":
            a.getWindow().getDecorView().performHapticFeedback(HapticFeedbackConstants.KEYBOARD_TAP);
            return;
        case "input":
            if (editor != null && (editor.getContext() != a || editor.token != id)) dismiss();
            if (editor == null) {
                editor = new Editor(a, id, p[2] != 0, p[3] != 0);
                root(a).addView(editor, new FrameLayout.LayoutParams(1, 1));
            }
            editor.sync(text, p[0], p[1]);
            return;
        case "dismiss":
            if (editor != null && editor.token == id) dismiss();
            return;
        case "create":
            WebView page = new WebView(a);
            pages.put(id, page);
            page.setVisibility(View.INVISIBLE);
            page.getSettings().setAllowFileAccess(false);
            page.getSettings().setAllowContentAccess(false);
            page.getSettings().setBlockNetworkLoads(true);
            page.getSettings().setJavaScriptEnabled(false);
            page.setWebViewClient(new WebViewClient() {
                @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest request) { return true; }
                @Override public boolean shouldOverrideUrlLoading(WebView v, String url) { return true; }
                @Override public void onPageFinished(WebView v, String url) {
                    if (v == pages.get(id)) event(id, "", 0, 0, -1, -1);
                }
                @Override public void onReceivedError(WebView v, WebResourceRequest req, WebResourceError error) {
                    if (req.isForMainFrame() && v == pages.get(id))
                        event(id, "WebView load failed", -1, -1, -1, -1);
                }
                @Override public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail detail) {
                    if (pages.get(id) == v) {
                        closePage(id, v);
                        event(id, "WebView renderer exited", -1, -1, -1, -1);
                    }
                    return true;
                }
            });
            // NativeActivity renders directly into the window surface. Its
            // content view tree can receive focus but is not composited on
            // top of that surface. Use a child window bounded by the Go clip.
            FrameLayout holder = new FrameLayout(a);
            holder.addView(page, new FrameLayout.LayoutParams(1, 1));
            PopupWindow panel = new PopupWindow(holder, 1, 1, false);
            panel.setAnimationStyle(0);
            panel.setClippingEnabled(false);
            windows.put(id, panel);
            page.loadDataWithBaseURL(null, text, "text/html", "UTF-8", null);
            return;
        }
        WebView v = pages.get(id);
        if (v == null) return;
        PopupWindow window = windows.get(id);
        switch (op) {
        case "close": closePage(id, v); break;
        case "focus": v.requestFocus(); break;
        case "hide": v.clearFocus(); window.dismiss(); break;
        case "place":
            float scale = a.getResources().getDisplayMetrics().density / 64f;
            for (int i = 0; i < p.length; i++) p[i] = Math.round(p[i] * scale);
            FrameLayout.LayoutParams layout = new FrameLayout.LayoutParams(p[2], p[3]);
            layout.gravity = Gravity.LEFT | Gravity.TOP;
            layout.leftMargin = -p[4];
            layout.topMargin = -p[5];
            v.setLayoutParams(layout);
            int width = p[6] - p[4], height = p[7] - p[5];
            if (width <= 0 || height <= 0) { window.dismiss(); break; }
            int x = p[0] + p[4], y = p[1] + p[5];
            if (window.isShowing()) window.update(x, y, width, height);
            else {
                window.setWidth(width);
                window.setHeight(height);
                window.showAtLocation(root(a), Gravity.LEFT | Gravity.TOP, x, y);
            }
            v.setVisibility(View.VISIBLE);
            break;
        }
    }

    private static void closePage(long id, WebView page) {
        pages.remove(id);
        PopupWindow panel = windows.get(id);
        windows.remove(id);
        if (panel != null) panel.dismiss();
        if (page.getParent() != null) ((ViewGroup) page.getParent()).removeView(page);
        page.stopLoading();
        page.destroy();
    }

    private static void dismiss() {
        Editor e = editor;
        editor = null;
        e.getContext().getSystemService(InputMethodManager.class).hideSoftInputFromWindow(e.getWindowToken(), 0);
        e.clearFocus();
        ((ViewGroup) e.getParent()).removeView(e);
        e.setText("");
    }

    // The real Android Editable owns composing spans. The Go canvas paints the
    // visible editor. Post once per input transaction, after spans have settled.
    private static final class Editor extends EditText implements TextWatcher {
        final long token;
        boolean syncing, queued;
        Editor(Activity activity, long id, boolean multiline, boolean secure) {
            super(activity);
            token = id;
            setAlpha(0);
            setSaveEnabled(false);
            setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO);
            setSingleLine(!multiline);
            setInputType(InputType.TYPE_CLASS_TEXT
                | (multiline ? InputType.TYPE_TEXT_FLAG_MULTI_LINE : 0)
                | (secure ? InputType.TYPE_TEXT_VARIATION_PASSWORD | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS : 0));
            setImeOptions((multiline ? EditorInfo.IME_ACTION_NONE : EditorInfo.IME_ACTION_DONE)
                    | EditorInfo.IME_FLAG_NO_EXTRACT_UI
                    | (secure && Build.VERSION.SDK_INT >= 26 ? EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING : 0));
            addTextChangedListener(this);
        }
        void sync(String text, int start, int end) {
            syncing = true;
            if (!text.contentEquals(getText())) setText(text);
            setSelection(start, end);
            syncing = false;
            if (requestFocus()) post(() -> {
                if (editor == this) getContext().getSystemService(InputMethodManager.class).showSoftInput(this, 0);
            });
        }
        void changed() {
            if (editor != this || syncing || queued) return;
            queued = true;
            post(() -> {
                queued = false;
                if (editor != this) return;
                Editable text = getText();
                int a = getSelectionStart(), b = getSelectionEnd();
                if (a >= 0 && b >= 0)
                    event(token, text.toString(), Math.min(a, b), Math.max(a, b),
                          BaseInputConnection.getComposingSpanStart(text), BaseInputConnection.getComposingSpanEnd(text));
            });
        }
        @Override public void onSelectionChanged(int a, int b) { super.onSelectionChanged(a, b); changed(); }
        public void afterTextChanged(Editable text) { changed(); }
        public void beforeTextChanged(CharSequence s, int start, int count, int after) {}
        public void onTextChanged(CharSequence s, int start, int before, int count) {}
        @Override public InputConnection onCreateInputConnection(EditorInfo info) {
            InputConnection input = super.onCreateInputConnection(info);
            if (input == null) return null;
            return new InputConnectionWrapper(input, false) {
                @Override public boolean finishComposingText() {
                    boolean ok = super.finishComposingText(); changed(); return ok;
                }
                @Override public boolean setComposingRegion(int start, int end) {
                    boolean ok = super.setComposingRegion(start, end); changed(); return ok;
                }
                @Override public boolean setComposingText(CharSequence s, int pos) {
                    boolean ok = super.setComposingText(s, pos); changed(); return ok;
                }
                @Override public boolean commitText(CharSequence s, int pos) {
                    boolean ok = super.commitText(s, pos); changed(); return ok;
                }
            };
        }
    }
}
