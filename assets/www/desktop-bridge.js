/* StudyPaws: Cross-platform Desktop Bridge (Windows .exe Go Backend & Arch Linux GTK4/WebKit6) */
(function () {
  // If Android Java bridge is already injected, keep it as-is.
  if (window.StudyPawsNative && typeof window.StudyPawsNative.isNativeApp === 'function') {
    window.SP_PLATFORM = 'android';
    return;
  }

  // Detect Linux GTK4/WebKit6 native bridge
  const isGtkWebKit = !!(
    window.webkit &&
    window.webkit.messageHandlers &&
    window.webkit.messageHandlers.studypaws
  );

  // Detect Go Windows/Desktop backend via query/hostname (served on 127.0.0.1 / localhost with /api/ping)
  const isLocalHostApp = !!(
    window.__SP_DESKTOP_MODE__ ||
    (location.protocol === 'http:' && (location.hostname === '127.0.0.1' || location.hostname === 'localhost'))
  );

  window.SP_PLATFORM = isGtkWebKit ? 'arch' : (isLocalHostApp ? 'windows' : 'web');

  let focusLocked = false;
  let backupCache = typeof window.__spInitBackup === 'string' ? window.__spInitBackup : '';
  let backendAvailable = isLocalHostApp;

  // Send JSON payload to GTK4/WebKit6 Python host
  function postGtk(type, payload) {
    if (!isGtkWebKit) return;
    try {
      window.webkit.messageHandlers.studypaws.postMessage(JSON.stringify({ type, ...(payload || {}) }));
    } catch (e) {}
  }

  // Send JSON payload to Go desktop HTTP backend
  function postApi(path, body, keepalive) {
    if (!backendAvailable) return;
    try {
      fetch(path, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body || {}),
        keepalive: !!keepalive
      }).catch(() => {});
    } catch (e) {}
  }

  // Preload backup state synchronously-ish from desktop host
  window.__spSetDesktopBackup = function (json) {
    backupCache = typeof json === 'string' ? json : '';
  };

  if (isLocalHostApp) {
    try {
      fetch('/api/state', { cache: 'no-store' })
        .then(r => (r.ok ? r.json() : null))
        .then(data => {
          if (data && typeof data.json === 'string' && data.json) {
            backupCache = data.json;
            try {
              if (!localStorage.getItem('studypaws_v1')) {
                localStorage.setItem('studypaws_v1', data.json);
                if (typeof window.__spReloadState === 'function') window.__spReloadState();
              }
            } catch (e) {}
          }
        })
        .catch(() => { backendAvailable = false; });

      // Heartbeat so Go backend exits cleanly when the window is closed
      const beat = () => postApi('/api/heartbeat', { locked: focusLocked });
      beat();
      setInterval(beat, 3000);
      window.addEventListener('beforeunload', () => {
        if (navigator.sendBeacon) {
          try {
            navigator.sendBeacon('/api/window-close', JSON.stringify({ locked: focusLocked }));
          } catch (e) {}
        }
      });
    } catch (e) {}
  }

  // Request browser/desktop fullscreen cleanly for Focus Mode
  function enterFullscreen() {
    try {
      if (!document.fullscreenElement && document.documentElement.requestFullscreen) {
        document.documentElement.requestFullscreen().catch(() => {});
      }
    } catch (e) {}
  }
  function exitFullscreen() {
    try {
      if (document.fullscreenElement && document.exitFullscreen) {
        document.exitFullscreen().catch(() => {});
      }
    } catch (e) {}
  }

  // Browser notification helper (for web fallback)
  function webNotify(title, body) {
    try {
      if (!('Notification' in window)) return;
      if (Notification.permission === 'granted') {
        new Notification(title, { body });
      } else if (Notification.permission !== 'denied') {
        Notification.requestPermission().then(p => {
          if (p === 'granted') new Notification(title, { body });
        }).catch(() => {});
      }
    } catch (e) {}
  }

  window.StudyPawsNative = {
    isNativeApp() { return isGtkWebKit || isLocalHostApp; },
    getPlatform() { return window.SP_PLATFORM; },

    updateTimerNotification(title, text, running) {
      this.updateTimerNotificationLocked(title, text, running, focusLocked);
    },

    updateTimerNotificationLocked(title, text, running, locked) {
      document.title = running ? `${title} • StudyPaws` : 'StudyPaws';
      if (isGtkWebKit) {
        postGtk('timerUpdate', { title, text, running: !!running, locked: !!locked });
      } else if (isLocalHostApp) {
        postApi('/api/timer', { title, text, running: !!running, locked: !!locked });
      }
    },

    setFocusLock(locked) {
      focusLocked = !!locked;
      if (isGtkWebKit) {
        postGtk('focusLock', { locked: focusLocked });
      } else if (isLocalHostApp) {
        postApi('/api/focus-lock', { locked: focusLocked });
      }
      if (focusLocked) enterFullscreen();
      else exitFullscreen();
    },

    isFocusLocked() { return focusLocked; },

    emergencyExit(minimizeApp) {
      focusLocked = false;
      exitFullscreen();
      if (isGtkWebKit) {
        postGtk('emergencyExit', { minimize: !!minimizeApp });
      } else if (isLocalHostApp) {
        postApi('/api/emergency-exit', { minimize: !!minimizeApp }, true);
      }
    },

    consumePendingEmergencyExit() { return false; },

    stopTimerNotification() {
      document.title = 'StudyPaws';
      if (isGtkWebKit) {
        postGtk('timerStop', {});
      } else if (isLocalHostApp) {
        postApi('/api/timer-stop', {});
      }
    },

    notifyPhaseComplete(title, text) {
      if (isGtkWebKit) {
        postGtk('notify', { title, text });
      } else if (isLocalHostApp) {
        postApi('/api/notify', { title, text });
      } else {
        webNotify(title, text);
      }
    },

    vibrate() {},
    vibratePattern() {},
    setKeepScreenOn(keepOn) {
      if (isGtkWebKit) {
        postGtk('keepAwake', { keepOn: !!keepOn });
      } else if (isLocalHostApp) {
        postApi('/api/keep-awake', { keepOn: !!keepOn });
      }
    },
    scheduleBreakReturn(endTimeMs) {
      const endMs = Math.max(0, Math.round(Number(endTimeMs) || 0));
      if (isGtkWebKit) {
        postGtk('scheduleBreakReturn', { endTimeMs: endMs });
      } else if (isLocalHostApp) {
        postApi('/api/break-schedule', { endTimeMs: endMs });
      }
    },
    cancelBreakReturn() {
      this.scheduleBreakReturn(0);
    },
    returnToApp() {
      if (isGtkWebKit) {
        postGtk('returnToApp', {});
      } else if (isLocalHostApp) {
        postApi('/api/return-to-app', {});
      }
    },
    startLanRelay() {
      if (isLocalHostApp) {
        return fetch('/api/relay/start', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ port: 8787 })
        }).then(r => r.json()).catch(() => ({ ok: false }));
      }
      if (isGtkWebKit) {
        postGtk('relayStart', {});
        return Promise.resolve({ ok: true, pending: true });
      }
      return Promise.resolve({ ok: false, error: 'LAN host requires Desktop app (.exe or Linux)' });
    },
    stopLanRelay() {
      if (isLocalHostApp) {
        return fetch('/api/relay/stop', { method: 'POST' }).then(r => r.json()).catch(() => ({ ok: false }));
      }
      if (isGtkWebKit) {
        postGtk('relayStop', {});
      }
      return Promise.resolve({ ok: true });
    },
    startGoogleOAuth(clientId) {
      if (isLocalHostApp) {
        return fetch('/api/oauth/start', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ clientId })
        }).then(r => r.json()).catch(() => ({ ok: false, error: 'OAuth unavailable' }));
      }
      return Promise.resolve({ ok: false, error: 'Use Quick Gmail Sign-In on this platform, or configure Google OAuth on desktop (.exe).' });
    },
    pollGoogleOAuth() {
      if (isLocalHostApp) {
        return fetch('/api/oauth/status', { cache: 'no-store' }).then(r => r.json()).catch(() => ({ active: false }));
      }
      return Promise.resolve({ active: false });
    },
    setStatusBarColor() {},

    openYtMusic(url) {
      const target = (url && url.trim()) ? url.trim() : 'https://music.youtube.com/';
      if (isGtkWebKit) {
        postGtk('openUrl', { url: target });
      } else if (isLocalHostApp) {
        postApi('/api/open-url', { url: target });
      } else {
        window.open(target, '_blank', 'noopener');
      }
    },

    openExternal(url) {
      this.openYtMusic(url);
    },

    shareText(text) {
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).catch(() => {});
      }
      if (isGtkWebKit) {
        postGtk('copyText', { text });
      }
    },

    saveBackup(json) {
      backupCache = json || '';
      if (isGtkWebKit) {
        postGtk('saveBackup', { json: backupCache });
      } else if (isLocalHostApp) {
        postApi('/api/state', { json: backupCache });
      }
    },

    loadBackup() {
      return backupCache || '';
    }
  };
})();
