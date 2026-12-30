# Contributing to StudyPaws

Thanks for checking out StudyPaws and wanting to make it better! Whether you're fixing a small CSS quirk, adding a new synthesized lo-fi track, improving Hyprland/Windows focus-lock handling, or tightening up the Android foreground service — contributions are welcome.

## A few ground rules

- **Keep it free and libre.** StudyPaws is licensed under **GPL-3.0-or-later**. Any code or assets you contribute need to be compatible with that license (no proprietary SDKs, tracking pixels, ads, or copyrighted audio files).
- **Keep it offline-first.** The core timer, pets, wallpapers, and built-in Web Audio studio should always work without an internet connection or an account.
- **No secrets in commits.** Never commit `.jks` keystores, signing passwords, or OAuth client secrets.
- **Be kind.** Keep issues, PR reviews, and discussions friendly, practical, and respectful.

## How to contribute

1. Fork the repo and create a branch for your change (`git checkout -b fix/my-tweak`).
2. Test your change where it applies:
   - Web UI (`assets/www/`): open in a Chromium/WebKit browser or run `studypaws-gtk.py`.
   - Desktop Go wrapper (`desktop/`): run `./build_desktop.sh`.
   - Android (`src/`, `res/`): run `./build_apk.sh` with your own keystore via `KEYSTORE_PASS`.
3. Open a pull request explaining **what** changed and **why**. Screenshots are awesome for UI tweaks!

## Reporting bugs

When opening an issue, it helps a lot if you include:
- Platform (Android version, Arch/Linux + compositor, or Windows)
- Steps to reproduce
- What happened vs. what you expected
