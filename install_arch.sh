#!/usr/bin/env bash
set -euo pipefail

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

mkdir -p "$HOME/.local/share/studypaws" "$HOME/.local/bin" "$HOME/.local/share/applications"
mkdir -p "$HOME/.local/share/icons/hicolor/48x48/apps" \
         "$HOME/.local/share/icons/hicolor/72x72/apps" \
         "$HOME/.local/share/icons/hicolor/96x96/apps" \
         "$HOME/.local/share/icons/hicolor/144x144/apps" \
         "$HOME/.local/share/icons/hicolor/192x192/apps"
rm -f "$HOME/.local/share/icons/hicolor/256x256/apps/studypaws.png"

rm -rf "$HOME/.local/share/studypaws/www"
cp -r "$PROJECT_DIR/assets/www" "$HOME/.local/share/studypaws/www"
cp "$PROJECT_DIR/studypaws-gtk.py" "$HOME/.local/share/studypaws/studypaws-gtk.py"
chmod +x "$HOME/.local/share/studypaws/studypaws-gtk.py"
if [ -f "$PROJECT_DIR/StudyPaws-linux" ]; then
  cp "$PROJECT_DIR/StudyPaws-linux" "$HOME/.local/share/studypaws/StudyPaws-linux"
  chmod +x "$HOME/.local/share/studypaws/StudyPaws-linux"
fi

cp "$PROJECT_DIR/res/mipmap-mdpi/ic_launcher.png"    "$HOME/.local/share/icons/hicolor/48x48/apps/studypaws.png"
cp "$PROJECT_DIR/res/mipmap-hdpi/ic_launcher.png"    "$HOME/.local/share/icons/hicolor/72x72/apps/studypaws.png"
cp "$PROJECT_DIR/res/mipmap-xhdpi/ic_launcher.png"   "$HOME/.local/share/icons/hicolor/96x96/apps/studypaws.png"
cp "$PROJECT_DIR/res/mipmap-xxhdpi/ic_launcher.png"  "$HOME/.local/share/icons/hicolor/144x144/apps/studypaws.png"
cp "$PROJECT_DIR/res/mipmap-xxxhdpi/ic_launcher.png" "$HOME/.local/share/icons/hicolor/192x192/apps/studypaws.png"

cat > "$HOME/.local/bin/studypaws" <<'EOF'
#!/usr/bin/env bash
export GDK_BACKEND="${GDK_BACKEND:-wayland,x11}"
exec /usr/bin/python3 "$HOME/.local/share/studypaws/studypaws-gtk.py" "$@"
EOF
chmod +x "$HOME/.local/bin/studypaws"

cat > "$HOME/.local/share/applications/studypaws.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=StudyPaws
GenericName=Focus Timer & Lo-Fi Studio
Comment=Cozy focus lock timer, Minecraft lo-fi studio, break-only group chat & custom profile
Exec=$HOME/.local/bin/studypaws
Icon=studypaws
Terminal=false
Categories=Education;
StartupNotify=true
StartupWMClass=com.studypaws.focus
Keywords=study;focus;pomodoro;timer;lofi;minecraft;moonpie;
EOF

if command -v desktop-file-validate >/dev/null 2>&1; then
  desktop-file-validate "$HOME/.local/share/applications/studypaws.desktop"
fi
if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database "$HOME/.local/share/applications" || true
fi
if command -v gtk-update-icon-cache >/dev/null 2>&1; then
  gtk-update-icon-cache -q -t -f "$HOME/.local/share/icons/hicolor" || true
fi

echo "SUCCESS: StudyPaws installed cleanly as a native app on this device!"
