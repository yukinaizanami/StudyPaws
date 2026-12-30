package main

import (
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed all:www
var embeddedWWW embed.FS

type oauthSession struct {
	ClientID     string
	CodeVerifier string
	RedirectURI  string
	State        string
	Done         bool
	Error        string
	Email        string
	Name         string
	Picture      string
}

type appState struct {
	mu             sync.Mutex
	focusLocked    bool
	keepAwake      bool
	breakEndTimeMs int64
	lastHeartbeat  time.Time
	windowSeen     bool
	statePath      string
	relay          *relayHub
	oauth          *oauthSession
	quitCh         chan struct{}
	quitOnce       sync.Once
}

func randomURLSafe(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func pkceChallenge(verifier string) string {
	h := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

func (a *appState) quit() {
	a.quitOnce.Do(func() {
		a.mu.Lock()
		a.focusLocked = false
		a.keepAwake = false
		a.mu.Unlock()
		if a.relay != nil {
			a.relay.stop()
		}
		platformSetFocusLock(false)
		platformSetKeepAwake(false)
		close(a.quitCh)
	})
}

func getDataDir() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	target := filepath.Join(dir, "StudyPaws")
	_ = os.MkdirAll(target, 0o755)
	return target
}

func readJSONBody(r *http.Request) map[string]any {
	out := map[string]any{}
	if r.Body == nil {
		return out
	}
	defer r.Body.Close()
	_ = json.NewDecoder(r.Body).Decode(&out)
	return out
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func main() {
	// Standalone headless relay mode: StudyPaws-linux --relay-only (or StudyPaws.exe --relay-only)
	for _, arg := range os.Args[1:] {
		if arg == "--relay-only" {
			hub := newRelayHub()
			port, urls, err := hub.start(8787)
			if err != nil {
				fmt.Fprintln(os.Stderr, "relay start failed:", err)
				os.Exit(1)
			}
			b, _ := json.Marshal(map[string]any{"ok": true, "port": port, "urls": urls})
			fmt.Println(string(b))
			select {}
		}
	}

	dataDir := getDataDir()
	state := &appState{
		lastHeartbeat: time.Now(),
		statePath:     filepath.Join(dataDir, "state.json"),
		relay:         newRelayHub(),
		quitCh:        make(chan struct{}),
	}

	sub, err := fs.Sub(embeddedWWW, "www")
	if err != nil {
		fmt.Fprintln(os.Stderr, "failed to mount embedded assets:", err)
		os.Exit(1)
	}
	fileServer := http.FileServer(http.FS(sub))

	mux := http.NewServeMux()
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "app": "StudyPaws"})
	})

	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			data, err := os.ReadFile(state.statePath)
			if err != nil {
				writeJSON(w, http.StatusOK, map[string]any{"json": ""})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"json": string(data)})
			return
		}
		if r.Method == http.MethodPost {
			body := readJSONBody(r)
			raw, _ := body["json"].(string)
			if raw == "" {
				_ = os.Remove(state.statePath)
			} else {
				_ = os.WriteFile(state.statePath, []byte(raw), 0o600)
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
			return
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
	})

	mux.HandleFunc("/api/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		state.lastHeartbeat = time.Now()
		state.windowSeen = true
		state.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/window-close", func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		locked := state.focusLocked
		state.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "locked": locked})
		if !locked {
			go func() {
				time.Sleep(1800 * time.Millisecond)
				state.mu.Lock()
				idle := time.Since(state.lastHeartbeat) > 1500*time.Millisecond
				state.mu.Unlock()
				if idle {
					state.quit()
				}
			}()
		}
	})

	mux.HandleFunc("/api/focus-lock", func(w http.ResponseWriter, r *http.Request) {
		body := readJSONBody(r)
		locked, _ := body["locked"].(bool)
		state.mu.Lock()
		state.focusLocked = locked
		keep := state.keepAwake
		state.mu.Unlock()
		platformSetFocusLock(locked)
		platformSetKeepAwake(locked || keep)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "locked": locked})
	})

	mux.HandleFunc("/api/emergency-exit", func(w http.ResponseWriter, r *http.Request) {
		body := readJSONBody(r)
		minimize, _ := body["minimize"].(bool)
		state.mu.Lock()
		state.focusLocked = false
		state.keepAwake = false
		state.breakEndTimeMs = 0
		state.mu.Unlock()
		platformSetFocusLock(false)
		platformSetKeepAwake(false)
		if minimize {
			platformMinimizeWindow()
		}
		platformNotify("StudyPaws", "Emergency exit complete — Focus Lock released.")
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/break-schedule", func(w http.ResponseWriter, r *http.Request) {
		body := readJSONBody(r)
		var endMs int64
		if f, ok := body["endTimeMs"].(float64); ok {
			endMs = int64(f)
		}
		state.mu.Lock()
		state.breakEndTimeMs = endMs
		if endMs > 0 {
			state.focusLocked = false
		}
		state.mu.Unlock()
		if endMs > 0 {
			platformSetFocusLock(false)
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "endTimeMs": endMs})
	})

	mux.HandleFunc("/api/return-to-app", func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		state.breakEndTimeMs = 0
		state.mu.Unlock()
		platformEnforceFocusLock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/keep-awake", func(w http.ResponseWriter, r *http.Request) {
		body := readJSONBody(r)
		keepOn, _ := body["keepOn"].(bool)
		state.mu.Lock()
		state.keepAwake = keepOn
		locked := state.focusLocked
		state.mu.Unlock()
		platformSetKeepAwake(keepOn || locked)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/timer", func(w http.ResponseWriter, r *http.Request) {
		body := readJSONBody(r)
		if locked, ok := body["locked"].(bool); ok {
			state.mu.Lock()
			changed := state.focusLocked != locked
			state.focusLocked = locked
			state.mu.Unlock()
			if changed {
				platformSetFocusLock(locked)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/timer-stop", func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		state.focusLocked = false
		state.mu.Unlock()
		platformSetFocusLock(false)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/notify", func(w http.ResponseWriter, r *http.Request) {
		body := readJSONBody(r)
		title, _ := body["title"].(string)
		text, _ := body["text"].(string)
		if title == "" {
			title = "StudyPaws"
		}
		go platformNotify(title, text)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/open-url", func(w http.ResponseWriter, r *http.Request) {
		body := readJSONBody(r)
		rawURL, _ := body["url"].(string)
		if strings.HasPrefix(rawURL, "http://") || strings.HasPrefix(rawURL, "https://") {
			go platformOpenURL(rawURL)
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	// Built-in LAN WebSocket Relay controls (real multi-device group study!)
	mux.HandleFunc("/api/relay/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, state.relay.status())
	})
	mux.HandleFunc("/api/relay/start", func(w http.ResponseWriter, r *http.Request) {
		body := readJSONBody(r)
		port := 8787
		if p, ok := body["port"].(float64); ok && int(p) > 0 {
			port = int(p)
		}
		actualPort, urls, err := state.relay.start(port)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "running": true, "port": actualPort, "urls": urls})
	})
	mux.HandleFunc("/api/relay/stop", func(w http.ResponseWriter, r *http.Request) {
		state.relay.stop()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "running": false})
	})

	// Real Google OAuth 2.0 + PKCE Loopback (requires user-provided Google Cloud Desktop Client ID)
	var serverPort int
	mux.HandleFunc("/api/oauth/start", func(w http.ResponseWriter, r *http.Request) {
		body := readJSONBody(r)
		clientID := strings.TrimSpace(fmt.Sprint(body["clientId"]))
		if clientID == "" || clientID == "<nil>" || !strings.Contains(clientID, ".apps.googleusercontent.com") {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Enter a valid Google OAuth Client ID (*.apps.googleusercontent.com)"})
			return
		}
		verifier := randomURLSafe(48)
		challenge := pkceChallenge(verifier)
		oauthSt := randomURLSafe(20)
		redirectURI := fmt.Sprintf("http://127.0.0.1:%d/oauth/callback", serverPort)
		state.mu.Lock()
		state.oauth = &oauthSession{
			ClientID:     clientID,
			CodeVerifier: verifier,
			RedirectURI:  redirectURI,
			State:        oauthSt,
		}
		state.mu.Unlock()
		q := url.Values{}
		q.Set("client_id", clientID)
		q.Set("redirect_uri", redirectURI)
		q.Set("response_type", "code")
		q.Set("scope", "openid email profile")
		q.Set("state", oauthSt)
		q.Set("code_challenge", challenge)
		q.Set("code_challenge_method", "S256")
		q.Set("prompt", "select_account")
		authURL := "https://accounts.google.com/o/oauth2/v2/auth?" + q.Encode()
		go platformOpenURL(authURL)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "redirectUri": redirectURI})
	})

	mux.HandleFunc("/api/oauth/status", func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		o := state.oauth
		state.mu.Unlock()
		if o == nil {
			writeJSON(w, http.StatusOK, map[string]any{"active": false})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"active":  true,
			"done":    o.Done,
			"error":   o.Error,
			"email":   o.Email,
			"name":    o.Name,
			"picture": o.Picture,
		})
	})

	mux.HandleFunc("/oauth/callback", func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("code")
		cbState := r.URL.Query().Get("state")
		errParam := r.URL.Query().Get("error")
		state.mu.Lock()
		o := state.oauth
		state.mu.Unlock()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if o == nil || cbState != o.State {
			_, _ = w.Write([]byte("<h3>Invalid or expired sign-in session. You can close this tab.</h3>"))
			return
		}
		if errParam != "" || code == "" {
			state.mu.Lock()
			o.Error = "Google sign-in cancelled: " + errParam
			o.Done = true
			state.mu.Unlock()
			_, _ = w.Write([]byte("<h3>Sign-in cancelled. You can close this tab and return to StudyPaws.</h3>"))
			return
		}
		// Exchange code for token using PKCE
		form := url.Values{}
		form.Set("code", code)
		form.Set("client_id", o.ClientID)
		form.Set("redirect_uri", o.RedirectURI)
		form.Set("grant_type", "authorization_code")
		form.Set("code_verifier", o.CodeVerifier)
		tokResp, err := http.PostForm("https://oauth2.googleapis.com/token", form)
		if err != nil {
			state.mu.Lock()
			o.Error = "Token exchange failed: " + err.Error()
			o.Done = true
			state.mu.Unlock()
			_, _ = w.Write([]byte("<h3>Could not reach Google to finish sign-in. You can close this tab.</h3>"))
			return
		}
		defer tokResp.Body.Close()
		var tok struct {
			AccessToken string `json:"access_token"`
			ErrorDesc   string `json:"error_description"`
		}
		_ = json.NewDecoder(tokResp.Body).Decode(&tok)
		if tok.AccessToken == "" {
			state.mu.Lock()
			o.Error = "Google rejected sign-in: " + tok.ErrorDesc
			o.Done = true
			state.mu.Unlock()
			_, _ = w.Write([]byte("<h3>Google sign-in failed. Return to StudyPaws to view details.</h3>"))
			return
		}
		req, _ := http.NewRequest("GET", "https://www.googleapis.com/oauth2/v3/userinfo", nil)
		req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		uiResp, err := http.DefaultClient.Do(req)
		if err != nil {
			state.mu.Lock()
			o.Error = "Failed to fetch profile info"
			o.Done = true
			state.mu.Unlock()
			_, _ = w.Write([]byte("<h3>Could not fetch Google profile. Return to StudyPaws.</h3>"))
			return
		}
		defer uiResp.Body.Close()
		var ui struct {
			Email   string `json:"email"`
			Name    string `json:"name"`
			Picture string `json:"picture"`
		}
		_ = json.NewDecoder(uiResp.Body).Decode(&ui)
		state.mu.Lock()
		o.Email = ui.Email
		o.Name = ui.Name
		o.Picture = ui.Picture
		o.Done = true
		state.mu.Unlock()
		go platformEnforceFocusLock()
		_, _ = w.Write([]byte("<!doctype html><html><body style='font-family:sans-serif;background:#110d1e;color:#fff;text-align:center;padding:60px'><h2>Signed in to StudyPaws!</h2><p>Welcome back. You can close this tab now.</p></body></html>"))
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			raw, err := fs.ReadFile(sub, "index.html")
			if err == nil {
				injected := strings.Replace(
					string(raw),
					"</head>",
					"<script>window.__SP_DESKTOP_MODE__ = true;</script>\n</head>",
					1,
				)
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				_, _ = w.Write([]byte(injected))
				return
			}
		}
		fileServer.ServeHTTP(w, r)
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, "failed to bind localhost port:", err)
		os.Exit(1)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	serverPort = port
	reqURL := fmt.Sprintf("http://127.0.0.1:%d/", port)

	srv := &http.Server{Handler: mux}
	go func() {
		_ = srv.Serve(ln)
	}()

	// Launch app window (Edge/Chrome/Brave --app mode on Windows, fallback on Unix)
	if err := platformLaunchAppWindow(reqURL, dataDir); err != nil {
		platformOpenURL(reqURL)
	}

	// Background Focus Lock guard (Windows keeps window topmost & focused while locked)
	go func() {
		t := time.NewTicker(800 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-state.quitCh:
				return
			case <-t.C:
				state.mu.Lock()
				locked := state.focusLocked
				breakEnd := state.breakEndTimeMs
				seen := state.windowSeen
				idle := time.Since(state.lastHeartbeat)
				if breakEnd > 0 && time.Now().UnixMilli() >= breakEnd {
					state.breakEndTimeMs = 0
					state.mu.Unlock()
					// Break finished! Bring StudyPaws automatically back to foreground
					platformEnforceFocusLock()
					go platformNotify("Break Over — Back to Focus! 🎯", "Returning to StudyPaws for your next study session.")
					continue
				}
				state.mu.Unlock()
				if locked {
					platformEnforceFocusLock()
				}
				// Auto-exit once window has closed and stayed gone (not while waiting on a break return!)
				if seen && !locked && breakEnd == 0 && idle > 12*time.Second {
					state.quit()
					return
				}
				// If browser never connected within 2 minutes, exit cleanly
				if !seen && idle > 2*time.Minute {
					state.quit()
					return
				}
			}
		}
	}()

	<-state.quitCh
	_ = srv.Close()
}
