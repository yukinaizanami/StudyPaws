//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	user32                      = syscall.NewLazyDLL("user32.dll")
	kernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procEnumWindows             = user32.NewProc("EnumWindows")
	procGetWindowTextW          = user32.NewProc("GetWindowTextW")
	procIsWindowVisible         = user32.NewProc("IsWindowVisible")
	procGetForegroundWindow     = user32.NewProc("GetForegroundWindow")
	procSetForegroundWindow     = user32.NewProc("SetForegroundWindow")
	procShowWindow              = user32.NewProc("ShowWindow")
	procSetWindowPos            = user32.NewProc("SetWindowPos")
	procSetThreadExecutionState = kernel32.NewProc("SetThreadExecutionState")
)

const (
	swShowMaximized = 3
	swMinimize      = 6
	swRestore       = 9

	hwndTopmost   = ^uintptr(0) // -1
	hwndNoTopmost = ^uintptr(1) // -2

	swpNoSize   = 0x0001
	swpNoMove   = 0x0002
	swpShowWin  = 0x0040

	esContinuous      = 0x80000000
	esSystemRequired  = 0x00000001
	esDisplayRequired = 0x00000002
)

func findStudyPawsHWND() uintptr {
	var found uintptr
	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
		buf := make([]uint16, 256)
		n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n > 0 {
			title := syscall.UTF16ToString(buf[:n])
			if strings.Contains(title, "StudyPaws") {
				found = hwnd
				return 0
			}
		}
		return 1
	})
	_, _, _ = procEnumWindows.Call(cb, 0)
	return found
}

func platformSetFocusLock(locked bool) {
	hwnd := findStudyPawsHWND()
	if hwnd == 0 {
		return
	}
	if locked {
		_, _, _ = procShowWindow.Call(hwnd, swShowMaximized)
		_, _, _ = procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpShowWin)
		_, _, _ = procSetForegroundWindow.Call(hwnd)
	} else {
		_, _, _ = procSetWindowPos.Call(hwnd, hwndNoTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpShowWin)
		_, _, _ = procShowWindow.Call(hwnd, swRestore)
	}
}

func platformEnforceFocusLock() {
	hwnd := findStudyPawsHWND()
	if hwnd == 0 {
		return
	}
	fg, _, _ := procGetForegroundWindow.Call()
	if fg != hwnd {
		_, _, _ = procShowWindow.Call(hwnd, swShowMaximized)
		_, _, _ = procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpShowWin)
		_, _, _ = procSetForegroundWindow.Call(hwnd)
	}
}

func platformMinimizeWindow() {
	hwnd := findStudyPawsHWND()
	if hwnd != 0 {
		_, _, _ = procShowWindow.Call(hwnd, swMinimize)
	}
}

func platformSetKeepAwake(on bool) {
	if on {
		_, _, _ = procSetThreadExecutionState.Call(uintptr(esContinuous | esSystemRequired | esDisplayRequired))
	} else {
		_, _, _ = procSetThreadExecutionState.Call(uintptr(esContinuous))
	}
}

func platformNotify(title, text string) {
	escTitle := strings.ReplaceAll(title, `'`, `''`)
	escText := strings.ReplaceAll(text, `'`, `''`)
	ps := fmt.Sprintf(`
Add-Type -AssemblyName System.Windows.Forms;
Add-Type -AssemblyName System.Drawing;
$n = New-Object System.Windows.Forms.NotifyIcon;
$n.Icon = [System.Drawing.SystemIcons]::Information;
$n.BalloonTipTitle = '%s';
$n.BalloonTipText = '%s';
$n.Visible = $true;
$n.ShowBalloonTip(4500);
Start-Sleep -Seconds 5;
$n.Dispose();
`, escTitle, escText)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-Command", ps)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Start()
}

func platformOpenURL(rawURL string) {
	escURL := strings.ReplaceAll(rawURL, `'`, `''`)
	ps := fmt.Sprintf(`Start-Process -FilePath '%s'`, escURL)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-Command", ps)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Start()
}

func findAppBrowser() string {
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("LocalAppData"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("LocalAppData"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
		filepath.Join(os.Getenv("LocalAppData"), "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
	}
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	for _, name := range []string{"msedge.exe", "chrome.exe", "brave.exe"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func platformLaunchAppWindow(url, dataDir string) error {
	browser := findAppBrowser()
	if browser == "" {
		return fmt.Errorf("no chromium browser found")
	}
	profileDir := filepath.Join(dataDir, "window-profile")
	_ = os.MkdirAll(profileDir, 0o755)
	args := []string{
		"--app=" + url,
		"--user-data-dir=" + profileDir,
		"--window-size=1120,780",
		"--autoplay-policy=no-user-gesture-required",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-features=TranslateUI",
	}
	cmd := exec.Command(browser, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}
