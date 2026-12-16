<!-- The text of the release on GitHub for the version in source/launcher/main.go (appVersion): the release job of
.github/workflows/ci.yml puts it into the draft release made by a push to main. Rewrite it for each version. -->
**Ttranslator 1.6** listens longer and talks hands-free: **dictation of up to 10 minutes** with the text appearing while you speak, a **conversation with the model without the button**, and a **translator for two** — each person speaks their own language and hears the other in it. The model can also get **your own instruction** — who it is, how it addresses you, its style. Big books open **from page … to page …**. The free, open-source **offline translator** runs on Windows, Linux, macOS and Android — a local language model on your own device: no cloud, no account, no telemetry.

## Downloads

| System | File |
|---|---|
| Windows 10/11, x86-64 | `Ttranslator-1.6-windows-x64.zip` |
| Linux, x86-64 (glibc 2.34+: Ubuntu 22.04+, Debian 12+, Fedora 36+, Arch, CachyOS, openSUSE…) | `Ttranslator-1.6-linux-x64.tar.gz` |
| macOS 13.3 or newer, Apple Silicon (M1 and newer) | `Ttranslator-1.6-macos-arm64.zip` |
| macOS 13.3 or newer, Intel | `Ttranslator-1.6-macos-x64.zip` |
| Android 9 or newer, 64-bit ARM (8 GB of memory or more is best) | `Ttranslator-1.6-android-arm64.apk` |

SHA-256 checksums are in `SHA256SUMS.txt`. Which Mac: Apple menu → About This Mac — “Chip Apple M…” is Apple Silicon, “Processor … Intel” is Intel.

## What’s new in 1.6

- **Dictation 🎤 and voice questions of up to 10 minutes**: the recording is divided at the pauses into pieces, and the model recognizes them one after another while you go on speaking — the text appears in the field as you speak. Press 🎤 again and the rest is recognized; if the languages differ, the text is translated, as before. Esc or **Stop** stops it; the text recognized so far stays.
- **Conversation with the model without the button**: the button next to 🎤 in **Ask the model** turns on a mode in which the model listens by itself — speak, after a pause of 1.5 seconds it answers by voice and listens again. While the program speaks, the microphone waits; where the **Conversation test** showed that the program does not hear itself, you can interrupt the answer by voice. 30 seconds of silence, the same button or Esc turn the mode off.
- **A translator for two**: the **For two** button at the top (on a phone — in the ⋮ menu) opens a window with two halves, each with its own language, voice and **Speak** button. One person speaks and presses the button again (or the other person presses theirs) — the program recognizes the speech, translates it and reads the translation aloud in the other person’s voice. On a phone the halves are at the top and the bottom, the top one upside down for the person opposite. **Copy** and **Save .txt** keep the whole conversation.
- **Big books — pages from … to …**: for a PDF or DjVu of more than 50 pages the program first asks which pages to open — all, or from one page to another. In the document window the row **Pages … to …** shows only the chosen pages, and **Recognize and translate all**, **Recognize**, **Translate** and **Save** work with them; what is recognized and translated on other pages is kept. Up to 1000 pages open at a time (500 before); a file saved from part of a book has the pages in its name.
- **Custom conversation settings**: in Settings → **Ask the model**, the model’s instruction and parameters can come from a text file next to the model — who it is, how to address you, the style, what it should know about you and the subject, the temperature and the answer length. The window **Conversation settings** opens with a template — exactly what the program tells the model now — and can load your own file; the file can also be edited in any text editor and is read before every question. Off by default.
- Updating from 1.0–1.5 keeps your models, voices, glossaries and settings.

## Getting started on Android

1. Open `Ttranslator-1.6-android-arm64.apk` on the phone or tablet and allow installing apps from this source (the browser or the file manager). Google Play Protect may say it does not know the developer: **More details → Install anyway**.
2. Start Ttranslator and press **Download** to get the model once (3.35 GB; better over Wi-Fi), or **Skip** and choose a model later. After that the app works offline.
3. The APK is signed with the project's own key. Its certificate's SHA-256 fingerprint: `E3:50:90:EC:9E:C7:60:64:84:D4:9B:AF:AF:6B:AE:EC:03:38:0D:70:04:81:99:0E:72:E1:30:40:01:68:0C:C8`. It installs over 1.2–1.5 as an update, keeping the models and data. Uninstalling the app deletes its models, voices, saved translations and glossaries — export what you need first.

**Windows, Linux and Mac:** unpack the archive (Windows, Linux) or drag `Ttranslator.app` into Applications (Mac) — details in [README.md](https://github.com/Allasoneteam/Ttranslator#getting-started). To update, close the program and unpack the new archive over the old folder, or replace the app on a Mac.

## What it does

- Translation between **15 languages** — English, Russian, German, French, Spanish, Italian, Portuguese (Brazil), Greek, Arabic, Japanese, Korean, Hindi, Simplified Chinese, Latin, Swedish — with several variants in different styles, back translation and “why like this?”; editing in the same language; your own glossary; LaTeX formulas kept intact.
- **Documents** page by page: pictures and scans, PDF and DjVu, Word and LibreOffice files, text files — saved as .docx, .odt or .txt; **speech**: dictation, a voice conversation with the model (also without the button), a translator for two and recordings.
- **Ask the model** about translations, terms and grammar; **reading aloud** with Supertonic and Piper voices; a built-in **test** to compare models on your device.
- **Interface in five languages**: English, Russian, German, Spanish and Chinese.

## Privacy

Your texts, documents and speech never leave the device: the microphone works only while 🎤 is on, the model recognizes the speech on the device, and the engine listens only on 127.0.0.1 and requires a random key (on Android the program inside the app requires a key of its own too, so other apps cannot read your translations). The network is used only to download the engine, models, the picture files of the models and voices from official sources, with the size and SHA-256 checked, and only after you confirm each download. The history of translations is kept only if you turn it on, and only on the device.

## License

MIT, © 2026 Allasoneteam and Ttranslator authors. Third-party components: llama.cpp (MIT), Gemma 4 models and their picture files (Google, ggml-org; Apache 2.0), PDF.js (Mozilla, Apache 2.0, with the JBIG2 decoder of PDFium — BSD-3-Clause, OpenJPEG — BSD-2-Clause, qcms — MIT), djvu-rs (MIT), sherpa-onnx (Apache 2.0, with espeak-ng, GPL-3.0), the Supertonic 3 voice (OpenRAIL-M) and Piper voices (the license of each voice is shown in the program), webview (MIT), Microsoft Edge WebView2 on Windows; in the Android app also onnxruntime (MIT) and the Go runtime (BSD). Details: `THIRD-PARTY.txt` in the archives; in the Android app — About → “Licences of the programs inside the app”, with the exact sources of espeak-ng.

The full guide is inside the program (Help, in every interface language) and in `README.txt` (installation in five languages, the full guide in Russian). Questions and feedback: Ttranslator@proton.me.

Special thanks to Ivan Gonoskov and Claude Opus 5.5 (Anthropic).
