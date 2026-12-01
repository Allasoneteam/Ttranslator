<!-- The text of the release on GitHub for the version in source/launcher/main.go (appVersion): the release job of
.github/workflows/ci.yml puts it into the draft release made by a push to main. Rewrite it for each version. -->
**Ttranslator 1.4** listens and talks: **dictation** with 🎤, a **voice conversation** with the model and **speech recordings** — voice messages, talks — are recognized by the same local model that translates, Gemma 4. The free, open-source **offline translator** runs on Windows, Linux, macOS and Android — a local language model on your own device: no cloud, no account, no telemetry.

## Downloads

| System | File |
|---|---|
| Windows 10/11, x86-64 | `Ttranslator-1.4-windows-x64.zip` |
| Linux, x86-64 (glibc 2.34+: Ubuntu 22.04+, Debian 12+, Fedora 36+, Arch, CachyOS, openSUSE…) | `Ttranslator-1.4-linux-x64.tar.gz` |
| macOS 13.3 or newer, Apple Silicon (M1 and newer) | `Ttranslator-1.4-macos-arm64.zip` |
| macOS 13.3 or newer, Intel | `Ttranslator-1.4-macos-x64.zip` |
| Android 9 or newer, 64-bit ARM (8 GB of memory or more is best) | `Ttranslator-1.4-android-arm64.apk` |

SHA-256 checksums are in `SHA256SUMS.txt`. Which Mac: Apple menu → About This Mac — “Chip Apple M…” is Apple Silicon, “Processor … Intel” is Intel.

## What’s new in 1.4

- **Dictation**: 🎤 next to the text field — click and speak (up to 30 seconds), click again, and the text appears in the field. If the language of the text and the language of the translation differ, the translation starts at once; if they are the same, the text just goes into the field. The speech is recognized by the **Gemma 4 model itself** (E2B or E4B), with the same additional file as for pictures (about 0.56 GB, offered for download the first time) — nothing new to install.
- **Voice conversation** in **Ask the model**: 🎤 — ask by voice (up to 30 seconds), 🎤 again — the model transcribes the question, which stays in the chat, and answers aloud, sentence by sentence while it is still writing. The language of the conversation is chosen in the window header; the answer length and the temperature are those of Settings. 🎤 during an answer interrupts it, **Stop** stops the voice, **Reset** erases the chat; while the model listens and thinks, the window has a purple frame with a spinning icon. On a 6-core desktop processor without a graphics card the first sound of the answer comes about 6 seconds after the end of the question with Gemma 4 E2B and about 9–13 seconds with E4B. The recognized question has a **Copy text** button.
- **Memory menu** of the ⏏ button (Gemma 4 from the catalog): load the speech and picture module in advance — then 🎤 and the voice conversation start at once, without reloading the model — or unload it to free memory; unload the model, or load it again with the module or without.
- **Speech recordings**: the **File** button also opens a recording — MP3, WAV, M4A, OGG, a voice message for example. It is divided at the pauses into parts of up to 30 seconds; each part is recognized and translated, and ▶ plays it.
- **Speech test** in the Test window: our voices read four phrases in each of the 15 languages and the model recognizes them — the share of wrong characters and the time, on your own device.
- **Conversation test** in the Test window: a minute-long check of a voice conversation with the model — the program's voice speaks, the microphone listens (does it hear the speakers; does the program hear itself with echo cancellation on), and the model answers by voice — how long you wait for the answer.
- The microphone works in the program window on Windows, Linux and macOS and in the Android app (the system asks once).
- Updating from 1.0–1.3 keeps your models, voices, glossaries and settings.

## Getting started on Android

1. Open `Ttranslator-1.4-android-arm64.apk` on the phone or tablet and allow installing apps from this source (the browser or the file manager). Google Play Protect may say it does not know the developer: **More details → Install anyway**.
2. Start Ttranslator and press **Download** to get the model once (3.35 GB; better over Wi-Fi), or **Skip** and choose a model later. After that the app works offline.
3. The APK is signed with the project's own key. Its certificate's SHA-256 fingerprint: `E3:50:90:EC:9E:C7:60:64:84:D4:9B:AF:AF:6B:AE:EC:03:38:0D:70:04:81:99:0E:72:E1:30:40:01:68:0C:C8`. It installs over 1.3 as an update, keeping the models and data. Uninstalling the app deletes its models, voices, saved translations and glossaries — export what you need first.

**Windows, Linux and Mac:** unpack the archive (Windows, Linux) or drag `Ttranslator.app` into Applications (Mac) — details in [README.md](https://github.com/Allasoneteam/Ttranslator#getting-started). To update, close the program and unpack the new archive over the old folder, or replace the app on a Mac.

## What it does

- Translation between **15 languages** — English, Russian, German, French, Spanish, Italian, Portuguese (Brazil), Greek, Arabic, Japanese, Korean, Hindi, Simplified Chinese, Latin, Swedish — with several variants in different styles, back translation and “why like this?”; editing in the same language; your own glossary; LaTeX formulas kept intact.
- **Documents** page by page: pictures and scans, PDFs, Word and LibreOffice files, text files; **speech**: dictation, a voice conversation with the model and recordings.
- **Ask the model** about translations, terms and grammar; **reading aloud** with Supertonic and Piper voices; a built-in **test** to compare models on your device.
- **Interface in five languages**: English, Russian, German, Spanish and Chinese.

## Privacy

Your texts, documents and speech never leave the device: the microphone works only while 🎤 is on, the model recognizes the speech on the device, and the engine listens only on 127.0.0.1 and requires a random key (on Android the program inside the app requires a key of its own too, so other apps cannot read your translations). The network is used only to download the engine, models, the picture files of the models and voices from official sources, with the size and SHA-256 checked, and only after you confirm each download.

## License

MIT, © 2026 Allasoneteam and Ttranslator authors. Third-party components: llama.cpp (MIT), Gemma 4 models and their picture files (Google, ggml-org; Apache 2.0), PDF.js (Mozilla, Apache 2.0, with the JBIG2 decoder of PDFium — BSD-3-Clause, OpenJPEG — BSD-2-Clause, qcms — MIT), sherpa-onnx (Apache 2.0, with espeak-ng, GPL-3.0), the Supertonic 3 voice (OpenRAIL-M) and Piper voices (the license of each voice is shown in the program), webview (MIT), Microsoft Edge WebView2 on Windows; in the Android app also onnxruntime (MIT) and the Go runtime (BSD). Details: `THIRD-PARTY.txt` in the archives; in the Android app — About → “Licences of the programs inside the app”, with the exact sources of espeak-ng.

The full guide is inside the program (Help, in every interface language) and in `README.txt` (installation in five languages, the full guide in Russian). Questions and feedback: Ttranslator@proton.me.

Special thanks to Ivan Gonoskov and Claude Opus 5.5 (Anthropic).
