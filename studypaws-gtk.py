#!/usr/bin/env python3
"""StudyPaws Native GTK4 + WebKitGTK 6.0 App for Arch Linux (Hyprland / Caelestia)."""

import json
import os
import shutil
import subprocess
import sys
import time
from pathlib import Path

import gi
gi.require_version("Gtk", "4.0")
gi.require_version("WebKit", "6.0")
from gi.repository import Gio, GLib, Gtk, WebKit

APP_ID = "com.studypaws.focus"
DATA_DIR = Path.home() / ".local" / "share" / "studypaws"
STATE_FILE = DATA_DIR / "state.json"

SCRIPT_DIR = Path(__file__).resolve().parent
WWW_CANDIDATES = [
    DATA_DIR / "www",
    SCRIPT_DIR / "assets" / "www",
]


def find_www_dir() -> Path:
    for p in WWW_CANDIDATES:
        if (p / "index.html").is_file():
            return p
    raise FileNotFoundError("Could not find StudyPaws www assets")


def send_notification(title: str, body: str) -> None:
    if shutil.which("notify-send"):
        try:
            subprocess.Popen(
                ["notify-send", "-a", "StudyPaws", "-i", "studypaws", title, body],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
            )
        except Exception:
            pass


def copy_wayland(text: str) -> None:
    if shutil.which("wl-copy"):
        try:
            proc = subprocess.Popen(
                ["wl-copy"],
                stdin=subprocess.PIPE,
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
            )
            proc.communicate(input=text.encode("utf-8"), timeout=2)
        except Exception:
            pass


def hyprctl_focus_self() -> None:
    if not shutil.which("hyprctl"):
        return
    try:
        out = subprocess.check_output(
            ["hyprctl", "activewindow", "-j"],
            stderr=subprocess.DEVNULL,
            timeout=1.0,
        ).decode("utf-8", errors="ignore")
        info = json.loads(out) if out.strip() else {}
        cls = (info.get("class") or "").lower()
        title = (info.get("title") or "").lower()
        if "studypaws" in cls or "studypaws" in title:
            return
        subprocess.Popen(
            ["hyprctl", "dispatch", "focuswindow", f"class:^{APP_ID}$"],
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
    except Exception:
        pass


class StudyPawsApp(Gtk.Application):
    def __init__(self):
        super().__init__(
            application_id=APP_ID,
            flags=Gio.ApplicationFlags.FLAGS_NONE,
        )
        self.win = None
        self.webview = None
        self.focus_locked = False
        self.guard_source_id = 0
        self.break_return_source_id = 0
        self.inhibit_cookie = 0
        self.relay_proc = None
        self.www_dir = find_www_dir()

    def do_activate(self):
        if self.win is not None:
            self.win.present()
            return

        DATA_DIR.mkdir(parents=True, exist_ok=True)
        self.win = Gtk.ApplicationWindow(application=self)
        self.win.set_title("StudyPaws")
        self.win.set_default_size(1120, 780)
        self.win.connect("close-request", self.on_close_request)

        # UserContentManager for native JS <-> Python bridge
        ucm = WebKit.UserContentManager()
        ucm.register_script_message_handler("studypaws", None)
        ucm.connect("script-message-received::studypaws", self.on_js_message)

        # Preload backup state before page scripts execute
        backup_json = ""
        if STATE_FILE.is_file():
            try:
                backup_json = STATE_FILE.read_text(encoding="utf-8")
            except Exception:
                backup_json = ""
        preload_js = (
            "window.__SP_GTK_HOST__ = true;"
            f"window.__spInitBackup = {json.dumps(backup_json)};"
            "try {"
            "  if (window.__spInitBackup && !localStorage.getItem('studypaws_v1')) {"
            "    localStorage.setItem('studypaws_v1', window.__spInitBackup);"
            "  }"
            "} catch (e) {}"
        )
        ucm.add_script(
            WebKit.UserScript(
                preload_js,
                WebKit.UserContentInjectedFrames.TOP_FRAME,
                WebKit.UserScriptInjectionTime.START,
                None,
                None,
            )
        )

        # Persistent WebKit storage inside ~/.local/share/studypaws/webkit
        net_session = WebKit.NetworkSession.new(
            str(DATA_DIR / "webkit-data"),
            str(DATA_DIR / "webkit-cache"),
        )
        self.webview = WebKit.WebView(
            user_content_manager=ucm,
            network_session=net_session,
        )

        settings = self.webview.get_settings()
        settings.set_enable_javascript(True)
        settings.set_enable_developer_extras(False)
        settings.set_allow_file_access_from_file_urls(True)
        settings.set_allow_universal_access_from_file_urls(True)
        settings.set_media_playback_requires_user_gesture(False)
        settings.set_enable_webgl(True)
        settings.set_enable_smooth_scrolling(True)

        self.webview.connect("decide-policy", self.on_decide_policy)

        index_uri = (self.www_dir / "index.html").as_uri()
        self.webview.load_uri(index_uri)

        # Also push backup cache into desktop-bridge.js once load completes
        self.webview.connect("load-changed", self.on_load_changed)

        self.win.set_child(self.webview)
        self.win.present()

    def on_load_changed(self, _webview, event):
        if event == WebKit.LoadEvent.FINISHED and STATE_FILE.is_file():
            try:
                raw = STATE_FILE.read_text(encoding="utf-8")
                js = f"window.__spSetDesktopBackup && window.__spSetDesktopBackup({json.dumps(raw)});"
                self.webview.evaluate_javascript(js, -1, None, None, None, None, None)
            except Exception:
                pass

    def on_decide_policy(self, _webview, decision, decision_type):
        if decision_type == WebKit.PolicyDecisionType.NAVIGATION_ACTION:
            nav = decision.get_navigation_action()
            req = nav.get_request()
            uri = req.get_uri() if req else ""
            lower = uri.lower()
            # Allow embedded YouTube / YT Music iframes inside the app
            allowed_embed = (
                "youtube-nocookie.com/embed/" in lower
                or "youtube.com/embed/" in lower
                or "googlevideo.com" in lower
                or "ytimg.com" in lower
                or "gstatic.com" in lower
            )
            if (uri.startswith("http://") or uri.startswith("https://")) and not allowed_embed:
                # Only hijack direct top-level link clicks, not background iframe requests
                try:
                    is_main = nav.is_user_gesture()
                except Exception:
                    is_main = True
                if is_main:
                    decision.ignore()
                    self.open_external(uri)
                    return True
        return False

    def open_external(self, url: str) -> None:
        try:
            subprocess.Popen(
                ["xdg-open", url],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
            )
        except Exception:
            pass

    def set_keep_awake(self, keep_on: bool) -> None:
        if keep_on and not self.inhibit_cookie and self.win:
            try:
                self.inhibit_cookie = self.inhibit(
                    self.win,
                    Gtk.ApplicationInhibitFlags.IDLE,
                    "StudyPaws Focus Session Active",
                )
            except Exception:
                self.inhibit_cookie = 0
        elif not keep_on and self.inhibit_cookie:
            try:
                self.uninhibit(self.inhibit_cookie)
            except Exception:
                pass
            self.inhibit_cookie = 0

    def set_focus_lock(self, locked: bool) -> None:
        self.focus_locked = bool(locked)
        if self.focus_locked:
            if self.win:
                self.win.fullscreen()
                self.win.present()
            self.set_keep_awake(True)
            if not self.guard_source_id:
                self.guard_source_id = GLib.timeout_add(900, self._focus_guard_tick)
        else:
            if self.guard_source_id:
                GLib.source_remove(self.guard_source_id)
                self.guard_source_id = 0
            if self.win:
                self.win.unfullscreen()
            self.set_keep_awake(False)

    def cancel_break_return(self) -> None:
        if self.break_return_source_id:
            GLib.source_remove(self.break_return_source_id)
            self.break_return_source_id = 0

    def schedule_break_return(self, end_time_ms: int) -> None:
        self.cancel_break_return()
        if end_time_ms <= 0:
            return
        remaining_ms = int(end_time_ms - time.time() * 1000)
        if remaining_ms <= 0:
            self._on_break_return_due()
            return
        # Ensure user is free to use other apps during break
        self.set_focus_lock(False)
        self.break_return_source_id = GLib.timeout_add(
            max(250, remaining_ms),
            self._on_break_return_due,
        )

    def _on_break_return_due(self) -> bool:
        self.break_return_source_id = 0
        send_notification(
            "Break Over — Back to Focus! 🎯",
            "Returning to StudyPaws for your next study session.",
        )
        if self.win:
            self.win.present()
        hyprctl_focus_self()
        if self.webview:
            try:
                self.webview.evaluate_javascript(
                    "window.spNativeAction && window.spNativeAction('breakOver')",
                    -1,
                    None,
                    None,
                    None,
                    None,
                    None,
                )
            except Exception:
                pass
        return False

    def _focus_guard_tick(self) -> bool:
        if not self.focus_locked:
            self.guard_source_id = 0
            return False
        hyprctl_focus_self()
        return True

    def start_lan_relay(self) -> None:
        if self.relay_proc and self.relay_proc.poll() is None:
            return
        candidates = [
            SCRIPT_DIR / "StudyPaws-linux",
            DATA_DIR / "StudyPaws-linux",
        ]
        relay_bin = next((p for p in candidates if p.is_file()), None)
        if not relay_bin:
            send_notification("StudyPaws Relay", "StudyPaws-linux binary not found.")
            return
        try:
            self.relay_proc = subprocess.Popen(
                [str(relay_bin), "--relay-only"],
                stdout=subprocess.PIPE,
                stderr=subprocess.DEVNULL,
                text=True,
            )
            line = self.relay_proc.stdout.readline().strip() if self.relay_proc.stdout else ""
            info = json.loads(line) if line else {}
            if self.webview and info.get("ok"):
                js = f"window.spRelayHostEvent && window.spRelayHostEvent({json.dumps(info)});"
                self.webview.evaluate_javascript(js, -1, None, None, None, None, None)
        except Exception:
            send_notification("StudyPaws Relay", "Could not start LAN relay server.")

    def stop_lan_relay(self) -> None:
        if self.relay_proc and self.relay_proc.poll() is None:
            try:
                self.relay_proc.terminate()
            except Exception:
                pass
        self.relay_proc = None

    def on_close_request(self, _win) -> bool:
        if self.focus_locked:
            send_notification(
                "🔒 Focus Lock Active!",
                "Press Esc 5× or tap Emergency Exit in StudyPaws to leave.",
            )
            return True
        self.stop_lan_relay()
        self.set_focus_lock(False)
        return False

    def on_js_message(self, _ucm, value) -> None:
        try:
            raw = value.to_string()
            msg = json.loads(raw)
        except Exception:
            return
        mtype = msg.get("type")
        if mtype == "saveBackup":
            data = msg.get("json", "")
            try:
                if data:
                    STATE_FILE.write_text(data, encoding="utf-8")
                elif STATE_FILE.exists():
                    STATE_FILE.unlink()
            except Exception:
                pass
        elif mtype == "focusLock":
            self.set_focus_lock(bool(msg.get("locked")))
        elif mtype == "scheduleBreakReturn":
            try:
                end_ms = int(float(msg.get("endTimeMs", 0) or 0))
            except Exception:
                end_ms = 0
            self.schedule_break_return(end_ms)
        elif mtype == "returnToApp":
            self.cancel_break_return()
            if self.win:
                self.win.present()
            hyprctl_focus_self()
        elif mtype == "emergencyExit":
            self.cancel_break_return()
            self.set_focus_lock(False)
            send_notification("StudyPaws", "Emergency exit complete — Focus Lock released.")
            if msg.get("minimize") and self.win:
                self.win.minimize()
        elif mtype == "timerUpdate":
            title = msg.get("title", "StudyPaws")
            if self.win:
                self.win.set_title(f"{title} • StudyPaws" if msg.get("running") else "StudyPaws")
            if "locked" in msg:
                new_lock = bool(msg.get("locked"))
                if new_lock != self.focus_locked:
                    self.set_focus_lock(new_lock)
        elif mtype == "timerStop":
            if self.win:
                self.win.set_title("StudyPaws")
            self.set_focus_lock(False)
        elif mtype == "notify":
            send_notification(msg.get("title", "StudyPaws"), msg.get("text", ""))
        elif mtype == "keepAwake":
            self.set_keep_awake(bool(msg.get("keepOn")) or self.focus_locked)
        elif mtype == "openUrl":
            url = msg.get("url", "")
            if url.startswith("http://") or url.startswith("https://"):
                self.open_external(url)
        elif mtype == "copyText":
            copy_wayland(str(msg.get("text", "")))
        elif mtype == "relayStart":
            self.start_lan_relay()
        elif mtype == "relayStop":
            self.stop_lan_relay()


def main():
    app = StudyPawsApp()
    sys.exit(app.run(sys.argv))


if __name__ == "__main__":
    main()
