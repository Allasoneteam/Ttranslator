# ttranslator-tts — reading aloud with the voice kept in memory (1.5)

The author's choice of 02.12.2026 ("option A"): a phrase no longer waits for sherpa-onnx-offline-tts to start and to
load the voice (about a second each time). `ttranslator-tts` loads the voice once and reads phrase after phrase; the
launcher (`source/launcher/ttsserver.go`) starts it with the first phrase, keeps it while texts are read aloud and
stops it after 10 minutes without a phrase, from the menu «Память», when another voice is chosen and at exit. Without
the program, or when it fails, every phrase is read by sherpa-onnx-offline-tts as before.

- `ttranslator-tts.c` — the program (C, MIT like the rest of Ttranslator). It calls the C API of the official
  sherpa-onnx library of the sherpa-onnx folder the launcher downloads with the first voice
  (`lib/sherpa-onnx-c-api.dll`, `lib/libsherpa-onnx-c-api.so`, `lib/libsherpa-onnx-c-api.dylib`; on Android —
  `libsherpa-onnx-c-api.so` of the APK), loaded while it runs (`--lib=PATH`). The voice's options are those of
  sherpa-onnx-offline-tts; the phrases come one per line of its input (`id`, language, speaker, speed, text — tab
  separated, UTF-8), the answers are a line, the speech (16-bit mono PCM) and a line with the hash of the speech
  (FNV-1a, 32 bits; "answers version 2", the 4th field of `ready`). The launcher does not play speech whose hash does
  not match: it reads the phrase with sherpa-onnx-offline-tts and does not use the program for 10 minutes. Its comment
  has the details. On Windows the output must be binary (`_setmode` on the descriptor itself: `_fdopen(…, "wb")` does
  not change it) — in text mode every byte 0x0A of the speech was written as 0x0D 0x0A, and the first phrase sounded
  as loud noise (the author's test build, 03.12.2026).
- `c-api.h` — the header of the sherpa-onnx C API, v1.13.7 (Apache License 2.0, Xiaomi Corporation; the tag
  v1.13.7, `sherpa-onnx/c-api/c-api.h` of github.com/k2-fsa/sherpa-onnx — the same file `android/build.sh` takes
  for the Android program), 167 345 bytes, SHA-256 `426db2c6acfb51e02143aece67c45779fae699d961c7c26ccf6f1388fdeaa2df`.
  The structures and functions of speech the program uses are the same in v1.13.8 (macOS): the two headers differ only
  in fields of speech recognition.
- `build.sh` — `ttranslator-tts.exe` (MinGW-w64, static: only system DLLs), `ttranslator-tts-linux` (gcc),
  `ttranslator-tts` (macOS, `sh build.sh macos`). `source/build.sh`, `source/release-macos.sh` and
  `android/build.sh` (as `libttranslator-tts.so`) build it themselves.

Tested by `source/launcher/ttsserver_test.go` (pieces of a phrase, joining, WAV) and `source/tests/e2e_v15_voice.py`
(the real program with sherpa-onnx and the voices of the test mirror: one program for many phrases, unloading,
English names, every answer whole, sherpa-onnx-offline-tts when the program fails); `TestTTSAnswer` — that speech
damaged as by a text-mode output on Windows is refused.
