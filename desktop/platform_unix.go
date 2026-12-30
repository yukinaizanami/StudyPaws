//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func platformSetFocusLock(locked bool) {
	if _, err := exec.LookPath("hyprctl"); err != nil {
		return
	}
	if locked {
		_ = exec.Command("hyprctl", "dispatch", "focuswindow", "title:StudyPaws").Run()
	}
}

func platformEnforceFocusLock() {
	if _, err := exec.LookPath("hyprctl"); err != nil {
		return
	}
	out, err := exec.Command("hyprctl", "activewindow").Output()
	if err == nil && !strings.Contains(strings.ToLower(string(out)), "studypaws") {
		_ = exec.Command("hyprctl", "dispatch", "focuswindow", "title:StudyPaws").Run()
	}
}

func platformMinimizeWindow() {}
func platformSetKeepAwake(on bool) {}

func platformNotify(title, text string) {
	if _, err := exec.LookPath("notify-send"); err == nil {
		_ = exec.Command("notify-send", "-a", "StudyPaws", title, text).Start()
	}
}

func platformOpenURL(rawURL string) {
	if _, err := exec.LookPath("xdg-open"); err == nil {
		_ = exec.Command("xdg-open", rawURL).Start()
	}
}

func platformLaunchAppWindow(url, dataDir string) error {
	for _, bin := range []string{"brave", "chromium", "google-chrome", "google-chrome-stable"} {
		if p, err := exec.LookPath(bin); err == nil {
			profileDir := filepath.Join(dataDir, "window-profile")
			_ = os.MkdirAll(profileDir, 0o755)
			cmd := exec.Command(p,
				"--app="+url,
				"--user-data-dir="+profileDir,
				"--window-size=1120,780",
				"--autoplay-policy=no-user-gesture-required",
				"--no-first-run",
			)
			return cmd.Start()
		}
	}
	return fmt.Errorf("no chromium browser found")
}
