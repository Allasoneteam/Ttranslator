<!-- The text of the release on GitHub for the version in source/launcher/main.go (appVersion): the release job of
.github/workflows/ci.yml puts it into the draft release made by a push to main. Rewrite it for each version. -->
**Ttranslator 1.5** works through whole documents: **Recognize and translate all** goes page by page, and the result is saved as a **Word or LibreOffice file** — the translation alone or side by side with the original. It also opens **DjVu** scans and the pictures inside .docx and .odt files, reads aloud **without a pause before each phrase** and says English names in English. The free, open-source **offline translator** runs on Windows, Linux, macOS and Android — a local language model on your own device: no cloud, no account, no telemetry.

## Downloads

| System | File |
|---|---|
| Windows 10/11, x86-64 | `Ttranslator-1.5-windows-x64.zip` |
| Linux, x86-64 (glibc 2.34+: Ubuntu 22.04+, Debian 12+, Fedora 36+, Arch, CachyOS, openSUSE…) | `Ttranslator-1.5-linux-x64.tar.gz` |
| macOS 13.3 or newer, Apple Silicon (M1 and newer) | `Ttranslator-1.5-macos-arm64.zip` |
| macOS 13.3 or newer, Intel | `Ttranslator-1.5-macos-x64.zip` |
| Android 9 or newer, 64-bit ARM (8 GB of memory or more is best) | `Ttranslator-1.5-android-arm64.apk` |

SHA-256 checksums are in `SHA256SUMS.txt`. Which Mac: Apple menu → About This Mac — “Chip Apple M…” is Apple Silicon, “Processor … Intel” is Intel.

## What’s new in 1.5

- **Save as .docx or .odt** in the document window: page headings, paragraphs, LaTeX formulas and the language of each paragraph (for spell checking; Arabic right to left). Choose **what to save**: the translation only; the original and the translation — as a two-column table, paragraph by paragraph, or **page by page**, the text of a page followed by its translation; or **only the text of the pages**, recognized by the model or taken from the file. Plain text (.txt) as before.
- **Recognize and translate all**: page after page, a scanned page (or a part of a speech recording) is recognized and translated at once; the top line shows the page and the total time, **Stop** stops. While a document is being processed, the screen stays on. Every page also has the same buttons for itself alone — recognize and translate, recognize, translate and **save just that page** — when one page is all you need.
- **Stop** during recognition restarts the model in a few seconds instead of letting it finish the picture (up to a minute), so the next request does not wait.
- **DjVu**: scans of books and articles open with the **File** button too. Pages with a text layer are taken as text at once, the other pages are recognized by the model. The DjVu reader (djvu-rs, WebAssembly) lies next to the page and works offline.
- **A bad text layer** in a PDF or DjVu: **Recognize with the model** on a page — or the **recognize pages with text too** checkbox for the whole document — has the model read such pages as pictures, and its text replaces the text from the file.
- **Pictures inside .docx and .odt** become pages of their own right after their part of the text; the model recognizes their text, as with scans.
- **Reading aloud without a pause before each phrase**: the voice is loaded once and stays in memory — it is unloaded after 10 minutes of silence, from the ⏏ **Memory** menu or when you exit.
- **English names in English**: the Supertonic voices read words in Latin letters within Russian, Greek, Arabic, Hindi, Japanese and Korean texts in English — “Python”, “Windows”, “C++” (“C plus plus”).
- **Long texts**: a text longer than 1000 characters can be translated as a document, in pages of up to 3000 characters — the **Translate as a document** button, or the **Do not limit the length of the text** setting.
- **History of translations** — off by default; turn it on in Settings or in the welcome window. It keeps the translations of the main window and whole documents, with search, **Translate again**, **Open** and **Erase all**; the History window shows the folder and the file of each entry.
- Updating from 1.0–1.4 keeps your models, voices, glossaries and settings.

## Getting started on Android

1. Open `Ttranslator-1.5-android-arm64.apk` on the phone or tablet and allow installing apps from this source (the browser or the file manager). Google Play Protect may say it does not know the developer: **More details → Install anyway**.
2. Start Ttranslator and press **Download** to get the model once (3.35 GB; better over Wi-Fi), or **Skip** and choose a model later. After that the app works offline.
3. The APK is signed with the project's own key. Its certificate's SHA-256 fingerprint: `E3:50:90:EC:9E:C7:60:64:84:D4:9B:AF:AF:6B:AE:EC:03:38:0D:70:04:81:99:0E:72:E1:30:40:01:68:0C:C8`. It installs over 1.2–1.4 as an update, keeping the models and data. Uninstalling the app deletes its models, voices, saved translations and glossaries — export what you need first.

**Windows, Linux and Mac:** unpack the archive (Windows, Linux) or drag `Ttranslator.app` into Applications (Mac) — details in [README.md](https://github.com/Allasoneteam/Ttranslator#getting-started). To update, close the program and unpack the new archive over the old folder, or replace the app on a Mac.

## What it does

- Translation between **15 languages** — English, Russian, German, French, Spanish, Italian, Portuguese (Brazil), Greek, Arabic, Japanese, Korean, Hindi, Simplified Chinese, Latin, Swedish — with several variants in different styles, back translation and “why like this?”; editing in the same language; your own glossary; LaTeX formulas kept intact.
- **Documents** page by page: pictures and scans, PDF and DjVu, Word and LibreOffice files, text files — saved as .docx, .odt or .txt; **speech**: dictation, a voice conversation with the model and recordings.
- **Ask the model** about translations, terms and grammar; **reading aloud** with Supertonic and Piper voices; a built-in **test** to compare models on your device.
- **Interface in five languages**: English, Russian, German, Spanish and Chinese.

## Privacy

Your texts, documents and speech never leave the device: the microphone works only while 🎤 is on, the model recognizes the speech on the device, and the engine listens only on 127.0.0.1 and requires a random key (on Android the program inside the app requires a key of its own too, so other apps cannot read your translations). The network is used only to download the engine, models, the picture files of the models and voices from official sources, with the size and SHA-256 checked, and only after you confirm each download. The history of translations is kept only if you turn it on, and only on the device.

## License

MIT, © 2026 Allasoneteam and Ttranslator authors. Third-party components: llama.cpp (MIT), Gemma 4 models and their picture files (Google, ggml-org; Apache 2.0), PDF.js (Mozilla, Apache 2.0, with the JBIG2 decoder of PDFium — BSD-3-Clause, OpenJPEG — BSD-2-Clause, qcms — MIT), djvu-rs (MIT), sherpa-onnx (Apache 2.0, with espeak-ng, GPL-3.0), the Supertonic 3 voice (OpenRAIL-M) and Piper voices (the license of each voice is shown in the program), webview (MIT), Microsoft Edge WebView2 on Windows; in the Android app also onnxruntime (MIT) and the Go runtime (BSD). Details: `THIRD-PARTY.txt` in the archives; in the Android app — About → “Licences of the programs inside the app”, with the exact sources of espeak-ng.

The full guide is inside the program (Help, in every interface language) and in `README.txt` (installation in five languages, the full guide in Russian). Questions and feedback: Ttranslator@proton.me.

Special thanks to Ivan Gonoskov and Claude Opus 5.5 (Anthropic).
