<p align="center">
  <img src="res/mipmap-xxxhdpi/ic_launcher.png" alt="StudyPaws icon" width="112" />
</p>

<h1 align="center">StudyPaws</h1>

<p align="center">
  A cozy, offline-first focus timer with a built-in lo-fi synth studio, break-only group study rooms, and a little pet buddy to keep you company.
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0--or--later-f9a8d4?style=flat-square" alt="License: GPL-3.0-or-later" /></a>
  <img src="https://img.shields.io/badge/FLOSS-free%20%26%20libre-c4b5fd?style=flat-square" alt="Free & Libre Software" />
  <img src="https://img.shields.io/badge/ads%20%26%20tracking-none-86efac?style=flat-square" alt="No ads or tracking" />
  <img src="https://img.shields.io/badge/platforms-Android%20%7C%20Linux%20%7C%20Windows-93c5fd?style=flat-square" alt="Platforms" />
</p>

---

I built StudyPaws because most focus apps lock basic stuff—ambient rain, timers longer than 25 minutes, decent themes, or even a simple study room—behind subscriptions and ads. StudyPaws is completely free, libre, offline-first, and stays out of your way until break time.

## Screenshots

<p align="center">
  <img src="screenshots/focus.png" alt="Focus Timer and Pet Buddy on Desktop" width="76%" />
  <img src="screenshots/mobile-focus.png" alt="Focus Timer on Mobile" width="21%" />
</p>

| Study Rooms (Break-Only Chat) | Ad-Free Lo-Fi & Minecraft Studio |
| :---: | :---: |
| ![Study Rooms](screenshots/rooms.png) | ![Lo-Fi Studio](screenshots/music.png) |

| Scoreboard & 7-Day Chart | Profile & Preferences |
| :---: | :---: |
| ![Scoreboard](screenshots/awards.png) | ![Profile](screenshots/profile.png) |

<details>
  <summary>First-run welcome screen</summary>
  <p align="center">
    <img src="screenshots/welcome.png" alt="Welcome screen" width="80%" />
  </p>
</details>

## What's inside

- **Custom focus & break cycles** — 30/5, 25/5, 50/10, 60/15, or set your own hours and daily goal.
- **Strict Focus Lock (with an escape hatch)** — Keeps the app pinned during focus sessions on Android, Windows, and Hyprland, then unlocks freely when your break starts. When the break hits `00:00`, it brings you back automatically. Need to leave early? Hit **Emergency Exit**, tap Back 5 times on Android, or press `Esc` 5 times on Linux.
- **Built-in offline Lo-Fi studio** — Procedurally synthesized right inside Web Audio (no copyrighted MP3s, no streaming, no ads). Includes cozy Minecraft-inspired felt-piano and cave-drift tracks, warm Rhodes lo-fi beats, a 200% boosted volume slider, and an ambient mixer (rain, vinyl crackle, fireplace, cafe, brown noise).
- **YouTube & YT Music support** — Paste any video or playlist link to play in-app, or launch YT Music directly.
- **Break-only study rooms** — Chat, react, and share notes or files *only* while on break. Works locally, across tabs via `BroadcastChannel`, or across phones and laptops over Wi-Fi using the built-in Go WebSocket relay (`--relay-only`).
- **Pet buddy & wallpapers** — Pick a cat or dog buddy (multiple coats, tap for hearts, levels up with your XP) and swap between animated wallpapers or upload your own photo.
- **Scoreboard, streaks & badges** — Tracks XP, streaks, daily progress, a 7-day chart, and recent sessions locally on your device.

## Privacy & Freedom

StudyPaws is **Free/Libre and Open Source Software** under the [GNU GPL v3 or later](LICENSE). You're free to run it, study how it works, change it, and share your own version—just keep forks free under the same license.

- No ads, no telemetry, no analytics SDKs.
- All stats, rooms, and custom photos stay on your device.
- Never asks for a Gmail password. The optional "Sign in with Gmail" screen only stores an email locally for your profile card, and the desktop build supports optional verified Google OAuth 2.0 + PKCE using your own Cloud Client ID.

## Running & Building

The shared UI lives in [`assets/www/`](assets/www/) (plain HTML, CSS, and vanilla JS—no bundler, no `node_modules`). You can literally open `assets/www/index.html` in a browser to try it out.

### Linux (Native GTK4 + WebKitGTK 6.0)

Tested on Arch Linux + Hyprland. Make sure you have `python-gobject`, `gtk4`, and `webkitgtk-6.0` installed, then:

```bash
./install_arch.sh
```

This installs StudyPaws into `~/.local/share/studypaws/`, creates a launcher at `~/.local/bin/studypaws`, and adds a desktop entry so it shows up in your app launcher.

### Desktop Standalone Binary (Linux & Windows)

The Go wrapper in [`desktop/`](desktop/) embeds the web UI into a single binary with zero CGO dependencies and includes the LAN WebSocket room relay.

```bash
./build_desktop.sh
```

Outputs `StudyPaws-linux` and `StudyPaws.exe`. To run a headless room relay server for multi-device group study:

```bash
./StudyPaws-linux --relay-only
# or on Windows:
StudyPaws.exe --relay-only
```

Then open **Rooms → Sync** in StudyPaws and enter the `ws://` address it prints (or put it behind TLS for `wss://` over the internet).

### Android APK

No Gradle required—[`build_apk.sh`](build_apk.sh) builds directly with `aapt2`, `javac` (JDK 17), `d8`, `zipalign`, and `apksigner`.

```bash
export ANDROID_SDK_ROOT="$HOME/android-sdk"
export KEYSTORE_PASS="choose-your-password"
./build_apk.sh
```

If you don't already have `studypaws-release.jks`, the script generates a fresh local signing keystore for you (which is ignored by `.gitignore`).

## Project layout

```text
StudyPaws/
├── assets/www/          # Shared UI, Web Audio lo-fi engine, pets & wallpapers
├── desktop/             # Go desktop wrapper + built-in LAN WebSocket relay
├── src/com/studypaws/   # Android MainActivity & StudyTimerService
├── res/                 # Android resources & app icons
├── screenshots/         # App screenshots
├── studypaws-gtk.py     # Native GTK4 + WebKitGTK 6.0 host for Linux
├── install_arch.sh      # Local Linux installer + .desktop entry
├── build_desktop.sh     # Builds Linux & Windows Go binaries
├── build_apk.sh         # Builds & signs the Android APK (no Gradle)
├── CONTRIBUTING.md      # How to pitch in
└── LICENSE              # GNU General Public License v3.0
```

## Contributing

Bug reports, new synthesized tracks, UI fixes, and platform improvements are always welcome! Check out [CONTRIBUTING.md](CONTRIBUTING.md) for the short version.

## License

Copyright (C) 2026 yukinaizanami and contributors.  
Licensed under the **GNU General Public License v3.0 or later** (`GPL-3.0-or-later`). See [LICENSE](LICENSE) for the full text.
