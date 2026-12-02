#!/bin/sh
# Rebuilds Ttranslator.exe (Windows) and ttranslator-linux in the parent folder, the own window
# (ttranslator-window.exe, ttranslator-window-linux; source/window) and the reading-aloud program with the voice in
# memory (ttranslator-tts.exe, ttranslator-tts-linux; source/tts, 1.5) if their build tools are there. The launcher for
# macOS (Intel and Apple Silicon) is only built to check it: Ttranslator.app is made on a Mac (source/release-macos.sh).
# Needs Go 1.24 or newer; no external modules. The icon of Ttranslator.exe comes from
# launcher/rsrc_windows_amd64.syso (after changing the drawing: cd launcher && go run make_icon.go).
# The own window needs (Ubuntu/Debian): g++ pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev g++-mingw-w64-x86-64;
# ttranslator-tts: gcc and gcc-mingw-w64-x86-64.
set -e
cd "$(dirname "$0")"
rm -rf launcher/ui_fallback
mkdir -p launcher/ui_fallback
cp ../ui/index.html ../ui/tests.txt launcher/ui_fallback/
cp -R ../ui/pdfjs launcher/ui_fallback/   # PDF.js (1.3): files read inside the window
cp -R ../ui/djvu launcher/ui_fallback/    # djvu-rs (1.5): DjVu files
cd launcher
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o ../../Ttranslator.exe .
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o ../../ttranslator-linux .
echo "built ../Ttranslator.exe and ../ttranslator-linux"
for arch in amd64 arm64; do
  CGO_ENABLED=0 GOOS=darwin GOARCH=$arch go build -trimpath -ldflags "-s -w" -o /dev/null .
done
echo "the launcher for macOS (amd64, arm64) builds"
cd ..
if command -v x86_64-w64-mingw32-g++ >/dev/null; then sh window/build.sh windows; else echo "skipped ttranslator-window.exe: no g++-mingw-w64-x86-64"; fi
if pkg-config --exists gtk+-3.0 webkit2gtk-4.1 2>/dev/null; then sh window/build.sh linux; else echo "skipped ttranslator-window-linux: no libwebkit2gtk-4.1-dev"; fi
if command -v x86_64-w64-mingw32-gcc >/dev/null; then sh tts/build.sh windows; else echo "skipped ttranslator-tts.exe: no gcc-mingw-w64-x86-64"; fi
if command -v gcc >/dev/null; then sh tts/build.sh linux; else echo "skipped ttranslator-tts-linux: no gcc"; fi
