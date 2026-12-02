#!/bin/sh
# Builds ttranslator-tts — the reading-aloud program that keeps the voice in memory (1.5, ttranslator-tts.c) — into
# the program folder:
#   ttranslator-tts.exe    Windows (cross-compiled with MinGW-w64, linked statically: only system DLLs)
#   ttranslator-tts-linux  Linux
#   ttranslator-tts        macOS 13.3 or newer (it goes into Ttranslator.app/Contents/MacOS)
# It needs only a C compiler and the header c-api.h of sherpa-onnx (here); the library of sherpa-onnx is loaded while
# the program runs. Ubuntu/Debian: gcc gcc-mingw-w64-x86-64; a Mac: Xcode or its Command Line Tools (clang).
#   sh build.sh            Linux and Windows;   sh build.sh linux   or   sh build.sh windows   one of them
#   sh build.sh macos      on a Mac; ARCH=x86_64 or ARCH=arm64 (default: the Mac's own)
set -e
cd "$(dirname "$0")"
OUT=${OUT:-../..}
what=${1:-all}
if [ "$what" = all ] || [ "$what" = linux ]; then
  gcc -std=c11 -D_DEFAULT_SOURCE -O2 -s -Wall -Wextra -I. ttranslator-tts.c -ldl -o "$OUT/ttranslator-tts-linux"
  echo "built $OUT/ttranslator-tts-linux"
fi
if [ "$what" = all ] || [ "$what" = windows ]; then
  x86_64-w64-mingw32-gcc -std=c11 -O2 -s -Wall -Wextra -I. ttranslator-tts.c -static -lshell32 -o "$OUT/ttranslator-tts.exe"
  echo "built $OUT/ttranslator-tts.exe"
fi
if [ "$what" = macos ]; then
  clang -std=c11 -O2 -Wall -Wextra -arch "${ARCH:-$(uname -m)}" -mmacosx-version-min=13.3 -I. ttranslator-tts.c \
    -o "$OUT/ttranslator-tts"
  echo "built $OUT/ttranslator-tts"
fi
