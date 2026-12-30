#!/usr/bin/env bash
set -euo pipefail

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SDK="${ANDROID_SDK_ROOT:-${ANDROID_HOME:-$HOME/android-sdk}}"
BT="${ANDROID_BUILD_TOOLS:-$SDK/build-tools/34.0.0}"
PLATFORM="${ANDROID_PLATFORM:-$SDK/platforms/android-34/android.jar}"
JAVA_HOME="${JAVA_HOME:-/usr/lib/jvm/java-17-openjdk}"
export PATH="$JAVA_HOME/bin:$PATH"

BUILD="$PROJECT_DIR/build"
rm -rf "$BUILD"
mkdir -p "$BUILD/gen" "$BUILD/obj" "$BUILD/dex" "$BUILD/res_compiled"

echo "1) Compiling resources with aapt2..."
"$BT/aapt2" compile --dir "$PROJECT_DIR/res" -o "$BUILD/res_compiled/res.zip"

echo "2) Linking resources + assets + manifest..."
"$BT/aapt2" link \
  -I "$PLATFORM" \
  --manifest "$PROJECT_DIR/AndroidManifest.xml" \
  -A "$PROJECT_DIR/assets" \
  --java "$BUILD/gen" \
  -o "$BUILD/app-unaligned.apk" \
  "$BUILD/res_compiled/res.zip" \
  --auto-add-overlay

echo "3) Compiling Java sources (JDK 17 -> bytecode 1.8)..."
javac -source 1.8 -target 1.8 \
  -bootclasspath "$PLATFORM" \
  -classpath "$PLATFORM" \
  -d "$BUILD/obj" \
  "$BUILD/gen/com/studypaws/focus/R.java" \
  "$PROJECT_DIR/src/com/studypaws/focus/StudyTimerService.java" \
  "$PROJECT_DIR/src/com/studypaws/focus/MainActivity.java"

echo "4) Converting bytecode to classes.dex with d8..."
find "$BUILD/obj" -name '*.class' > "$BUILD/classes.list"
"$BT/d8" --release --lib "$PLATFORM" --output "$BUILD/dex" @"$BUILD/classes.list"

echo "5) Packaging classes.dex into APK..."
(cd "$BUILD/dex" && zip -q -u "$BUILD/app-unaligned.apk" classes.dex)

echo "6) Zip-aligning APK..."
"$BT/zipalign" -f -p 4 "$BUILD/app-unaligned.apk" "$BUILD/app-aligned.apk"

KEYSTORE="${KEYSTORE_PATH:-$PROJECT_DIR/studypaws-release.jks}"
KEY_ALIAS="${KEYSTORE_ALIAS:-studypaws}"
KEY_PASS="${KEYSTORE_PASS:-}"
if [ -z "$KEY_PASS" ]; then
  read -r -s -p "Keystore password (set KEYSTORE_PASS to skip prompt): " KEY_PASS
  echo ""
fi
if [ -z "$KEY_PASS" ]; then
  echo "Error: KEYSTORE_PASS cannot be empty." >&2
  exit 1
fi
if [ ! -f "$KEYSTORE" ]; then
  echo "7) Generating signing keystore..."
  keytool -genkeypair -v \
    -keystore "$KEYSTORE" \
    -alias "$KEY_ALIAS" \
    -keyalg RSA -keysize 2048 -validity 10000 \
    -storepass "$KEY_PASS" -keypass "$KEY_PASS" \
    -dname "CN=StudyPaws, OU=Study, O=StudyPaws, L=Local, ST=Local, C=XX"
fi

OUT_APK="$PROJECT_DIR/StudyPaws.apk"
echo "8) Signing APK (v1 + v2 + v3)..."
"$BT/apksigner" sign \
  --ks "$KEYSTORE" \
  --ks-key-alias "$KEY_ALIAS" \
  --ks-pass "pass:$KEY_PASS" \
  --key-pass "pass:$KEY_PASS" \
  --v1-signing-enabled true \
  --v2-signing-enabled true \
  --v3-signing-enabled true \
  --out "$OUT_APK" \
  "$BUILD/app-aligned.apk"

echo "9) Verifying APK..."
"$BT/apksigner" verify --verbose "$OUT_APK"
"$BT/zipalign" -c 4 "$OUT_APK"
"$BT/aapt2" dump badging "$OUT_APK" | head -n 20
ls -lh "$OUT_APK"
echo "SUCCESS: $OUT_APK"
