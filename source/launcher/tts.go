package main

// Read aloud: Piper voices (small VITS speech models) spoken by sherpa-onnx's program sherpa-onnx-offline-tts.
// Both come from the official sherpa-onnx releases on GitHub; they are downloaded only when the user asks for a
// voice (version pinned, size and SHA-256 checked) and are not part of the program's archive. Every request
// starts the program once — loading the voice and speaking a phrase take about a second — and returns a WAV file;
// nothing stays in memory between phrases.

import (
	"bytes"
	"compress/bzip2"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

const (
	ttsVersion = "v1.13.7" // Windows and Linux
	// macOS (author's decision of 13.11.2026): v1.13.8, the last release before 2.0 (which removed espeak-ng). The
	// onnxruntime of v1.13.7 for macOS needs macOS 14.4 (CoreML) and 14.0 (std::pmr) and is built for 15.5; that of
	// v1.13.8 is built for macOS 11 (arm64) and 10.15 (x86_64), so the voices read on every macOS the app runs on
	// (13.3+). Windows and Linux stay on v1.13.7 for now.
	ttsVersionMac = "v1.13.8"
	ttsReleases   = "https://github.com/k2-fsa/sherpa-onnx/releases/download/"
	voiceRelease  = "https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/"
	voiceSamples  = "https://rhasspy.github.io/piper-samples/"
	ttsMaxChars   = 2000             // one request; the window sends sentences of a few hundred characters
	ttsTimeout    = 60 * time.Second // one phrase normally takes about a second
)

// ttsPackage is the sherpa-onnx release archive for this platform (shared build: the program, onnxruntime and
// the sherpa-onnx libraries).
type ttsPackage struct {
	Version string
	Asset   string
	Size    int64
	SHA256  string
}

// URL of the archive in the official sherpa-onnx release of its version.
func (p ttsPackage) URL() string { return ttsReleases + p.Version + "/" + p.Asset }

func currentTTSPackage() (ttsPackage, bool) { return ttsPackageFor(runtime.GOOS, runtime.GOARCH) }

// ttsPackageFor: sizes and checksums of the official sherpa-onnx release files (Windows and Linux v1.13.7, macOS
// v1.13.8).
func ttsPackageFor(goos, goarch string) (ttsPackage, bool) {
	switch goos + "/" + goarch {
	case "windows/amd64":
		return ttsPackage{ttsVersion, "sherpa-onnx-" + ttsVersion + "-win-x64-shared-MD-Release.tar.bz2", 20117803,
			"e78b44e0aa68f2fe4540ffa06994c586056d889beb70176801c7c62a338f769c"}, true
	case "linux/amd64":
		return ttsPackage{ttsVersion, "sherpa-onnx-" + ttsVersion + "-linux-x64-shared.tar.bz2", 27884774,
			"95b9f4358e2d5522a0bd987c3ee91128e31f8abf4340927cab32e438300f3c24"}, true
	case "darwin/amd64", "darwin/arm64":
		return ttsPackage{ttsVersionMac, "sherpa-onnx-" + ttsVersionMac + "-osx-universal2-shared.tar.bz2", 43567145,
			"2249f97f10df7d828af1b0d10e3d1eeaa2198b60b9a999a7ed853c150181ccfd"}, true
	}
	return ttsPackage{}, false
}

func ttsExeName() string {
	if runtime.GOOS == "windows" {
		return "sherpa-onnx-offline-tts.exe"
	}
	return "sherpa-onnx-offline-tts"
}

// VoiceSpec is a Piper voice packed by sherpa-onnx: the archive holds one folder (Dir) with the model, tokens.txt
// and espeak-ng-data — or, for Chinese, a pronunciation lexicon and text rules instead of espeak-ng-data. A voice
// that sherpa-onnx has not packed into an archive is made of separate files (Parts) put into that folder.
type VoiceSpec struct {
	ID      string      `json:"id"`
	Lang    string      `json:"lang"`    // language code of the interface lists (ru, en, de, …)
	Name    string      `json:"name"`    // name of the voice
	Gender  string      `json:"gender"`  // "female" or "male"
	License string      `json:"license"` // licence of the voice (of its training data)
	NC      bool        `json:"nc"`      // the licence allows only non-commercial use
	Dir     string      `json:"dir"`
	Model   string      `json:"model"`
	SID     int         `json:"sid"`  // speaker of a voice with several speakers
	URL     string      `json:"url"`  // the archive, or the first of the parts
	Page    string      `json:"page"` // samples to listen to
	Size    int64       `json:"size"` // of the archive, or of all the parts
	SHA256  string      `json:"sha256"`
	Lexicon string      `json:"lexicon,omitempty"` // a voice without espeak-ng (Chinese): its lexicon file…
	Rules   []string    `json:"rules,omitempty"`   // …and the rules that spell out numbers, dates and phone numbers
	Parts   []VoicePart `json:"parts,omitempty"`   // a voice made of separate files instead of one archive
	Via     string      `json:"via,omitempty"`     // the voice's own language when it reads another one (Latin: "it")
	Respell string      `json:"respell,omitempty"` // the text is respelled first: "la-church" — Latin in Italian spelling, "la-classical" — the stress marked for espeak-ng's Latin (latin.go)
	Espeak  string      `json:"espeak,omitempty"`  // the voice reads with this espeak-ng voice instead of its own: a copy of its model (espeakModel)
	Engine  string      `json:"engine,omitempty"`  // "" — a Piper voice (VITS); engineSupertonic — the Supertonic 3 model (one archive for many languages)
	Pace    float64     `json:"pace,omitempty"`    // the voice reads at this share of the chosen speed (0 — as chosen): Latin is slower (voiceSpeed)
}

// engineSupertonic: a catalogue entry of the Supertonic 3 model (supertonicCatalog).
const engineSupertonic = "supertonic"

// VoicePart is one file of a voice made of parts; an archive (.tar.bz2) is unpacked into the voice's folder.
type VoicePart struct {
	URL    string `json:"url"`
	File   string `json:"file"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

func piperVoice(id, lang, name, gender, license string, nc bool, voice string, size int64, sha string) VoiceSpec {
	dir := "vits-piper-" + voice
	return VoiceSpec{ID: id, Lang: lang, Name: name, Gender: gender, License: license, NC: nc, Dir: dir, Model: voice + ".onnx",
		URL: voiceRelease + dir + ".tar.bz2", Page: voiceSamples + "#" + voice, Size: size, SHA256: sha}
}

// lexiconVoice: a voice that reads with a lexicon and text rules (files in its archive) instead of espeak-ng.
func lexiconVoice(v VoiceSpec, lexicon string, rules ...string) VoiceSpec {
	v.Lexicon, v.Rules = lexicon, rules
	return v
}

// speaker: one speaker of a voice with several (its number in speaker_id_map of the voice's .onnx.json).
func speaker(v VoiceSpec, sid int) VoiceSpec {
	v.SID = sid
	return v
}

// otherLanguage: a voice of another language (via) that reads this one, the text respelled first (respell): the
// Italian voice that reads Latin with the church pronunciation.
func otherLanguage(v VoiceSpec, via, respell string) VoiceSpec {
	v.Via, v.Respell = via, respell
	return v
}

// espeakRules: the voice reads with the rules (the espeak-ng voice) of another language. sherpa-onnx takes the
// espeak-ng voice only from the model's metadata, so the program makes a copy of the model with that voice
// (espeakModel): the Italian Paola reads Latin with the classical pronunciation of espeak-ng's Latin rules
// (author's request of 25.10.2026, the sample «B classical»). The archive is the same: both entries share it.
func espeakRules(v VoiceSpec, voice string) VoiceSpec {
	v.Espeak = voice
	return v
}

// paced: the voice reads at pace × the speed chosen in the settings.
func paced(v VoiceSpec, pace float64) VoiceSpec {
	v.Pace = pace
	return v
}

// latinPace: Paola reads Latin at the pace of Italian — about 6.6 syllables a second, too fast for Latin even at
// 70 % (the author, 17.11.2026). sherpa-onnx slows a voice down less than the speed says (speed 0.7 makes the speech
// only about 1.2 times longer), so at 0.65 Latin is about 5 syllables a second at 100 % and about 4 at 70 %
// (measured with the Caesar and Cicero phrases of the tests, 17.11.2026).
const latinPace = 0.65

// voiceSpeed: the speed of sherpa-onnx for a request: the speed of the settings (0.5–2, otherwise 1) times the
// voice's pace.
func voiceSpeed(v *VoiceSpec, speed float64) float64 {
	if speed < 0.5 || speed > 2 {
		speed = 1
	}
	if v != nil && v.Pace > 0 {
		speed *= v.Pace
	}
	return speed
}

// respellFor prepares the text for the voice (Latin for an Italian voice: latin.go).
func respellFor(v *VoiceSpec, text string) string {
	switch v.Respell {
	case "la-church":
		return respellLatinChurch(text)
	case "la-classical":
		return respellLatinClassical(text)
	}
	return text
}

// partsVoice: a voice made of separate files — the model and tokens.txt, and espeak-ng-data from its archive.
// No voice of the catalogue needs it now (the Spanish MLS 9972 did until 0.9.4); it stays for a voice that
// sherpa-onnx keeps only as separate files.
func partsVoice(id, lang, name, gender, license string, nc bool, voice string, parts ...VoicePart) VoiceSpec {
	v := VoiceSpec{ID: id, Lang: lang, Name: name, Gender: gender, License: license, NC: nc, Dir: "vits-piper-" + voice,
		Model: voice + ".onnx", URL: parts[0].URL, Page: voiceSamples + "#" + voice, SHA256: parts[0].SHA256, Parts: parts}
	for _, p := range parts {
		v.Size += p.Size
	}
	return v
}

// espeak-ng-data of sherpa-onnx: the same files as in every Piper archive of its release (the third part of a
// voice made of parts)
var espeakPart = VoicePart{URL: voiceRelease + "espeak-ng-data.tar.bz2", File: "espeak-ng-data.tar.bz2", Size: 7252012,
	SHA256: "4135ccf82e1f40613491c0874d4945ae9e9c7840933d8e25a6f9e003d9ebf533"}

// Supertonic 3 (Supertone; author's request of 15.11.2026 after listening to samples: "one voice for all languages,
// perhaps by default"): one model of the official sherpa-onnx release (tts-models; sherpa-onnx supports it since
// v1.13.2) reads 31 languages — all of the program's but Chinese and Latin — with 10 speakers (sid 0–4 female F1–F5,
// 5–9 male M1–M5); the language is given with --lang, the text needs no espeak-ng. Checked 15.11.2026 with Whisper
// turbo (Arabic, Greek, Hindi, Japanese, Korean: 0–3 % of the characters wrong); numbers are sometimes read wrongly
// in Russian, German and Arabic. Licence of the model: OpenRAIL-M (use-based restrictions: no impersonation, no
// hiding that the speech is synthetic), the code MIT. The catalogue has one entry per language, all in one folder:
// the archive is downloaded once, choosing it makes it the voice of every language it reads (chooseVoice), deleting
// it deletes it for all; the speaker is config.json "supertonic_speaker".
const (
	supertonicDir      = "sherpa-onnx-supertonic-3-tts-int8-2026-05-11"
	supertonicSize     = 128774318
	supertonicSHA256   = "82fa96f91c4ef8abaae3a14a3f4153facf88bed821d1f7331cec2700f432c427"
	supertonicSpeakers = 10
	supertonicPage     = "https://huggingface.co/spaces/Supertone/supertonic-3"
	// the speaker until one is chosen: M4 — neutral and balanced in almost every language (the author's choice
	// after listening, 17.11.2026)
	supertonicDefaultSpeaker = 8
)

// supertonicFiles: the model's files in its folder (the program needs all of them).
var supertonicFiles = []string{"duration_predictor.int8.onnx", "text_encoder.int8.onnx", "vector_estimator.int8.onnx",
	"vocoder.int8.onnx", "tts.json", "unicode_indexer.bin", "voice.bin"}

// supertonicLangs: the languages of the program that Supertonic 3 reads (its codes are the program's).
var supertonicLangs = []string{"ru", "en", "de", "fr", "es", "el", "sv", "it", "pt", "ar", "ja", "ko", "hi"}

func supertonicCatalog() []VoiceSpec {
	vs := make([]VoiceSpec, 0, len(supertonicLangs))
	for _, l := range supertonicLangs {
		vs = append(vs, VoiceSpec{ID: "supertonic-" + l, Lang: l, Name: "Supertonic", Gender: "female", License: "OpenRAIL-M",
			Engine: engineSupertonic, Dir: supertonicDir, Model: "text_encoder.int8.onnx",
			URL: voiceRelease + supertonicDir + ".tar.bz2", Page: supertonicPage, Size: supertonicSize, SHA256: supertonicSHA256})
	}
	return vs
}

// supertonicGender: sid 0–4 are the female speakers, 5–9 the male ones (by the pitch of their voices).
func supertonicGender(sid int) string {
	if sid >= supertonicSpeakers/2 {
		return "male"
	}
	return "female"
}

// The voices chosen by the author (21.10.2026; Chinese 22.10.2026, Spanish 22.10.2026 — see below) and, for
// Russian and English, a voice with a free licence. 1.1 (13–14.11.2026, the author's request after listening to
// 25 voices of an experiment: "the especially good ones, without repeats"): French gets two voices, and English,
// German, Spanish and Swedish a male voice next to the female one — each read the eight phrases of voice_check.py
// well (word errors of Whisper: Siwis 13 %, Pierre 13 %, Ryan 0 %, Thorsten 6 %, Davefx 3 %, NST 13 %). Left out:
// the Greek Rapunzelina (the only Greek Piper voice: short phrases come out as mush), the Russian Irina (good, but
// its RHVoice data has no stated licence), voices of languages the program does not translate. Licences are those of the voices' training data (MODEL_CARD
// of each voice). Before a voice goes into the catalogue: source/tests/voice_check.py (does it read the text?).
//
// Spanish: es_ES-mls_9972-low (0.9.3) read short phrases as invented words, two to five times too long — a flaw of
// the model itself (the same with the original Piper file; trained on long audiobook passages), which is probably
// why sherpa-onnx leaves the MLS voices out of its release. The author chose instead the female speaker (F, sid 1)
// of the two-speaker es_ES-sharvard-medium.
//
// Supertonic comes first: once downloaded, it reads every language that has no voice chosen for it (activeVoiceID).
var voiceSpecs = append(supertonicCatalog(), []VoiceSpec{
	piperVoice("ru-ruslan", "ru", "Ruslan", "male", "CC BY-NC-SA 4.0", true, "ru_RU-ruslan-medium", 67210684,
		"0690b1cad01f86e8db9ba988af24898bdc1af774e23cb2e46b9c730269b6fd83"),
	piperVoice("ru-dmitri", "ru", "Dmitri", "male", "CC0", false, "ru_RU-dmitri-medium", 67188551,
		"c86d0803737de13d441923ff3b3f309482fab8d7af3ec85949942809eb9a3660"),
	piperVoice("en-hfc-female", "en", "HFC female", "female", "CC BY-NC-SA 4.0", true, "en_US-hfc_female-medium", 67228166,
		"3fffdceb0c65bd9415a085d09c3cb88cc82f9d74a6ca453f8ce7fc5eaee81ff8"),
	piperVoice("en-ljspeech", "en", "LJSpeech", "female", "public domain", false, "en_US-ljspeech-medium", 67169893,
		"3dfb4b759d8be032a4903a9538d128b0fda2a06ab1de6cbc2d93a97e2dd83dba"),
	// the only good male English voice with a stated licence; the quality "high" (larger, 116 MB)
	piperVoice("en-ryan", "en", "Ryan", "male", "CC BY-NC-SA 4.0", true, "en_US-ryan-high", 115630708,
		"6a71edf4d308b9cb2eaeadc8d1f3c6bf96120ecb7fe52c29a2b6e139c59760ed"),
	piperVoice("de-kerstin", "de", "Kerstin", "female", "CC0", false, "de_DE-kerstin-low", 67107768,
		"4bfe121d5f690a3b87acecd7ae1e70b48f4589ce6ae9f45a1809e6eb19fad97b"),
	piperVoice("de-thorsten", "de", "Thorsten", "male", "CC0", false, "de_DE-thorsten-medium", 67214254,
		"50487d9c95fdf2191f31d2588569381063ba1591dcd4c7d4bdd30f12b2191714"),
	piperVoice("sv-alma", "sv", "Alma", "female", "CC BY 4.0", false, "sv_SE-alma-medium", 67154700,
		"4ab8212595575e52595bc95c37d0b4f79450c0f00b63496346cdc5941d913edc"),
	piperVoice("sv-nst", "sv", "NST", "male", "CC0", false, "sv_SE-nst-medium", 67144884,
		"5aed0f5ab75135fc3ba6a4f3567e171d72df753305b08a01ca42f79411587f67"),
	speaker(piperVoice("es-sharvard-f", "es", "Sharvard", "female", "CC BY 3.0", false, "es_ES-sharvard-medium", 80318184,
		"b30a7a83df0518f0ee1c7039506648cade99f1f9b498fc49ed2ced2e2536bb5a"), 1),
	piperVoice("es-davefx", "es", "Davefx", "male", "CC0", false, "es_ES-davefx-medium", 67184952,
		"a3f6beb54a9cb893279f72978a22f807a4d9fc9c7848157b524d5cc7b7f58b22"),
	// French: the female Siwis and the male speaker Pierre (sid 1) of the two-speaker UPMC voice (the female
	// speaker 0, Jessica, is not in the catalogue)
	piperVoice("fr-siwis", "fr", "Siwis", "female", "CC BY 4.0", false, "fr_FR-siwis-medium", 67207459,
		"375909aa30842b3a4efa10b1beb1d761af792960ae6873b4d53889f96c66195b"),
	speaker(piperVoice("fr-upmc-pierre", "fr", "Pierre", "male", "CC BY-SA 4.0", false, "fr_FR-upmc-medium", 80422639,
		"e9830a331a16f6cc5ef3116a287065e015d3495c3f56b974889a266da7f89a7f"), 1),
	lexiconVoice(piperVoice("zh-chaowen", "zh", "Chaowen", "male", "CC0", false, "zh_CN-chaowen-medium", 60443846,
		"1b69bdcf10bb6331c7f8a7591940febeb175c6bb86caa3802d96531f8e4ad211"), "lexicon.txt", "phone.fst", "date.fst", "number.fst"),
	// Latin (author's choice by samples, 24.10.2026): no Piper voice reads Latin, so the Italian voice Paola does,
	// with the church pronunciation (latin.go). Its data set (huggingface.co/datasets/paolapersico1/Voice-Dataset-Italian)
	// is CC0. Both Latin voices read slower than Italian (latinPace, 1.3).
	paced(otherLanguage(piperVoice("la-paola", "la", "Paola", "female", "CC0", false, "it_IT-paola-medium", 67221173,
		"7541f75778afa164e44e34baaef63befad7698595df26a95ca944b63ef1a16b4"), "it", "la-church"), latinPace),
	// the same voice with the classical pronunciation (author's choice, 25.10.2026): espeak-ng's Latin rules, the
	// stress marked by latin.go; the same archive (Dir) — downloaded once for both
	paced(espeakRules(otherLanguage(piperVoice("la-paola-classical", "la", "Paola", "female", "CC0", false, "it_IT-paola-medium", 67221173,
		"7541f75778afa164e44e34baaef63befad7698595df26a95ca944b63ef1a16b4"), "it", "la-classical"), "la"), latinPace),
	// 1.2, the new languages of translation (checked with voice_check.py, 13–14.11.2026). Italian: Paola (the same
	// archive as the Latin voices: downloaded once for all three) and the male Riccardo (M-AILABS data set: LibriVox
	// recordings, a BSD-style licence). Brazilian Portuguese: Faber (CC0 data); Cadu and Jeff were checked too, but
	// they read worse and add nothing (the author's choice, 15.11.2026). Arabic has no voice yet: the only one
	// (ar_JO-kareem) reads slowly and wrongly without vowel marks and its data set states no licence.
	piperVoice("it-paola", "it", "Paola", "female", "CC0", false, "it_IT-paola-medium", 67221173,
		"7541f75778afa164e44e34baaef63befad7698595df26a95ca944b63ef1a16b4"),
	piperVoice("it-riccardo", "it", "Riccardo", "male", "M-AILABS (BSD)", false, "it_IT-riccardo-x_low", 26496614,
		"8ad0791558ae2b3e96054fc5756ae3ae2f6457fb1765bc01f43bbab85e0a7021"),
	piperVoice("pt-faber", "pt", "Faber", "male", "CC0", false, "pt_BR-faber-medium", 67183065,
		"7add3f923ad6bc25ca8a192805fd1a64d1b3893e4611c4a9719545a825039a83"),
}...)

// Test hooks, used only when the environment variables are set: TDOC_TTS_URL replaces the sherpa-onnx archive
// URL (size and checksum are then not checked), TDOC_TEST_VOICES points to a JSON list of VoiceSpec.
var ttsURLOverride string

func applyTTSTestOverrides() {
	ttsURLOverride = os.Getenv("TDOC_TTS_URL")
	if n, err := strconv.Atoi(os.Getenv("TDOC_TTS_IDLE")); err == nil && n > 0 { // seconds (ttsserver.go)
		ttsIdleOverride = time.Duration(n) * time.Second
	}
	if p := os.Getenv("TDOC_TEST_VOICES"); p != "" {
		b, err := os.ReadFile(p)
		var vs []VoiceSpec
		if err == nil && json.Unmarshal(b, &vs) == nil && len(vs) > 0 {
			voiceSpecs = vs
			logger.Printf("test voices from %s", p)
		}
	}
}

func findVoice(id string) *VoiceSpec {
	for i := range voiceSpecs {
		if voiceSpecs[i].ID == id {
			v := voiceSpecs[i]
			return &v
		}
	}
	return nil
}

func (a *App) voicesDir() string            { return filepath.Join(a.modelsDir, "voices") }
func (a *App) voiceDir(v *VoiceSpec) string { return filepath.Join(a.voicesDir(), v.Dir) }

// voiceParts are the downloads of a voice: its archive, or its separate files.
func voiceParts(v *VoiceSpec) []VoicePart {
	if len(v.Parts) > 0 {
		return v.Parts
	}
	return []VoicePart{{URL: v.URL, File: path.Base(v.URL), Size: v.Size, SHA256: v.SHA256}}
}

// partPath is where a download of a voice is kept until it is unpacked or moved: an archive in the voices folder
// (as before 0.9.3), the separate files in a folder of their own (<Dir>.download), so that tokens.txt of two voices
// never meet.
func (a *App) partPath(v *VoiceSpec, p VoicePart) string {
	if len(v.Parts) == 0 {
		return filepath.Join(a.voicesDir(), p.File)
	}
	return filepath.Join(a.voicesDir(), v.Dir+".download", p.File)
}

// voicePartial is how much of a voice has been downloaded so far (finished parts and the unfinished one).
func (a *App) voicePartial(v *VoiceSpec) int64 {
	var n int64
	for _, p := range voiceParts(v) {
		dest := a.partPath(v, p)
		if st, err := os.Stat(dest); err == nil && len(v.Parts) > 0 && st.Size() == p.Size {
			n += p.Size
		} else if st, err := os.Stat(dest + ".part"); err == nil {
			n += st.Size()
		}
	}
	return n
}

// removeVoiceDownloads deletes unfinished downloads of a voice.
func (a *App) removeVoiceDownloads(v *VoiceSpec) {
	if len(v.Parts) > 0 {
		_ = os.RemoveAll(filepath.Join(a.voicesDir(), v.Dir+".download"))
		return
	}
	_ = os.Remove(a.partPath(v, voiceParts(v)[0]) + ".part")
}

func (a *App) voicePresent(v *VoiceSpec) bool {
	d := a.voiceDir(v)
	if v.Engine == engineSupertonic {
		for _, f := range supertonicFiles {
			if st, err := os.Stat(filepath.Join(d, f)); err != nil || st.IsDir() || st.Size() == 0 {
				return false
			}
		}
		return true
	}
	need := []string{v.Model, "tokens.txt"}
	if v.Lexicon != "" {
		need = append(append(need, v.Lexicon), v.Rules...)
	}
	for _, f := range need {
		st, err := os.Stat(filepath.Join(d, f))
		if err != nil || st.IsDir() || st.Size() == 0 {
			return false
		}
	}
	if v.Lexicon != "" {
		return true
	}
	st, err := os.Stat(filepath.Join(d, "espeak-ng-data"))
	return err == nil && st.IsDir()
}

// chooseVoice makes v the voice of its language (config.json "voices"); a Supertonic entry — of every language
// Supertonic reads: one choice for all of them (author's request of 15.11.2026). A Piper voice chosen afterwards
// replaces it for its own language only. Caller holds a.mu.
func (a *App) chooseVoice(v *VoiceSpec) {
	if a.cfg.Voices == nil {
		a.cfg.Voices = map[string]string{}
	}
	if v.Engine == engineSupertonic {
		for i := range voiceSpecs {
			if voiceSpecs[i].Engine == engineSupertonic && voiceSpecs[i].Dir == v.Dir {
				a.cfg.Voices[voiceSpecs[i].Lang] = voiceSpecs[i].ID
			}
		}
	} else {
		a.cfg.Voices[v.Lang] = v.ID
	}
	a.saveConfig(a.cfg)
}

// supertonicSpeaker: the Supertonic speaker chosen in the voice menu (config.json "supertonic_speaker", 0–9), or
// the default one. Caller holds a.mu.
func (a *App) supertonicSpeaker() int {
	if p := a.cfg.SupertonicSpeaker; p != nil && *p >= 0 && *p < supertonicSpeakers {
		return *p
	}
	return supertonicDefaultSpeaker
}

// activeVoiceID is the voice that reads a language: the one chosen for it (config.json "voices"), or else the
// first downloaded voice of that language in the catalogue. Caller holds a.mu.
func (a *App) activeVoiceID(lang string) string {
	if id := a.cfg.Voices[lang]; id != "" {
		if v := findVoice(id); v != nil && v.Lang == lang && a.voicePresent(v) {
			return id
		}
	}
	for i := range voiceSpecs {
		if voiceSpecs[i].Lang == lang && a.voicePresent(&voiceSpecs[i]) {
			return voiceSpecs[i].ID
		}
	}
	return ""
}

type ttsMeta struct {
	Version string `json:"version"`
	Exe     string `json:"exe"`
}

// ttsExe returns the installed sherpa-onnx program (engine/<os>-<arch>/tts.json), or "". A program copied from
// another computer or unpacked by hand without tts.json (0.9.5: the folder sherpa-onnx-… copied into
// engine/<os>-<arch>) is found and remembered in tts.json, as the engine is (serverPath). Caller holds a.mu.
func (a *App) ttsExe() string {
	if b, err := os.ReadFile(filepath.Join(a.engineDir, "tts.json")); err == nil {
		var m ttsMeta
		if json.Unmarshal(b, &m) == nil && m.Exe != "" {
			p := filepath.Join(a.engineDir, filepath.FromSlash(m.Exe))
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				ensureExecutable(p, st)
				return p
			}
		}
	}
	if a.vdl.Active && a.vdl.Item == "tts" {
		return "" // being downloaded or unpacked right now
	}
	found := ""
	_ = filepath.WalkDir(a.engineDir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == ttsExeName() && found == "" && ttsComplete(p) {
			found = p
		}
		return nil
	})
	if found == "" {
		return ""
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(found, 0o755)
	}
	if rel, err := filepath.Rel(a.engineDir, found); err == nil {
		meta, _ := json.MarshalIndent(ttsMeta{Version: "manual", Exe: filepath.ToSlash(rel)}, "", "  ")
		if os.WriteFile(filepath.Join(a.engineDir, "tts.json"), meta, 0o644) == nil {
			logger.Printf("sherpa-onnx found (copied or unpacked by hand): %s", found)
		}
	}
	return found
}

// ttsComplete: next to the program found by hand there is its runtime library (onnxruntime) — not a folder whose
// unpacking was cut off half way.
func ttsComplete(exe string) bool {
	dir := filepath.Dir(exe)
	for _, p := range []string{
		filepath.Join(dir, "onnxruntime.dll"),                   // Windows: bin/
		filepath.Join(dir, "..", "lib", "libonnxruntime.so"),    // Linux: lib/ next to bin/
		filepath.Join(dir, "..", "lib", "libonnxruntime.dylib"), // macOS
	} {
		if st, err := os.Stat(p); err == nil && st.Size() > 0 {
			return true
		}
	}
	return false
}

func (a *App) ttsURL(pkg ttsPackage) string {
	if ttsURLOverride != "" {
		return ttsURLOverride
	}
	if pkg.Asset == "" {
		return ""
	}
	return pkg.URL()
}

// ttsStateJSON describes read-aloud for /api/state. Caller holds a.mu.
func (a *App) ttsStateJSON() map[string]any {
	pkg, ok := currentTTSPackage()
	u := a.ttsURL(pkg)
	exe := a.ttsExe()
	speaker := a.supertonicSpeaker()
	voices := []map[string]any{}
	for i := range voiceSpecs {
		v := &voiceSpecs[i]
		present := a.voicePresent(v)
		var partial int64
		if !present {
			partial = a.voicePartial(v)
		}
		parts := []map[string]any{}
		for _, p := range voiceParts(v) {
			parts = append(parts, map[string]any{"url": p.URL, "file": p.File, "size": p.Size})
		}
		gender := v.Gender
		if v.Engine == engineSupertonic {
			gender = supertonicGender(speaker)
		}
		voices = append(voices, map[string]any{
			"id": v.ID, "lang": v.Lang, "name": v.Name, "gender": gender, "license": v.License, "nc": v.NC,
			"url": v.URL, "page": v.Page, "file": path.Base(v.URL), "size": v.Size, "parts": parts, "via": v.Via, "respell": v.Respell,
			"present": present, "active": present && a.activeVoiceID(v.Lang) == v.ID, "partial": partial, "engine": v.Engine,
		})
	}
	return map[string]any{
		"engine": map[string]any{
			"present": exe != "", "supported": ok || ttsURLOverride != "", "version": pkg.Version,
			"url": u, "file": path.Base(u), "dir": a.engineDir, "size": pkg.Size,
		},
		"voices":     voices,
		"voices_dir": a.voicesDir(),
		"loaded":     a.ttsLoaded, // 1.5: the voice in memory (ttsserver.go), "" — none
		"download":   a.vdl,
		"supertonic": map[string]any{"speaker": speaker, "speakers": supertonicSpeakers},
	}
}

// ---------------------------------------------------------------- downloads

func (a *App) setVDL(f func(d *DownloadState)) {
	a.mu.Lock()
	f(&a.vdl)
	a.mu.Unlock()
}

// startVoiceDownload downloads a voice (and, the first time, the sherpa-onnx program) in the background. The
// download has its own state: the model, the translation and the window keep working meanwhile. v == nil: only the
// sherpa-onnx program (voices copied from another computer are there, the program is not — 0.9.5).
func (a *App) startVoiceDownload(v *VoiceSpec) error {
	pkg, supported := currentTTSPackage()
	a.mu.Lock()
	if a.vdl.Active {
		a.mu.Unlock()
		return errors.New(tr("идёт скачивание голоса, дождитесь окончания"))
	}
	needTTS := a.ttsExe() == ""
	if needTTS && !supported && ttsURLOverride == "" {
		a.mu.Unlock()
		return fmt.Errorf(tr("платформа %s/%s пока не поддерживается"), runtime.GOOS, runtime.GOARCH)
	}
	name := ""
	if v != nil {
		name = v.ID
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.vdlCancel = cancel
	a.vdl = DownloadState{Active: true, Item: "voice", Name: name}
	if v == nil {
		a.vdl.Item = "tts"
	}
	a.mu.Unlock()

	go func() {
		defer cancel()
		var err error
		if needTTS {
			err = a.downloadTTS(ctx, pkg, name)
		}
		if err == nil && v != nil && !a.voicePresent(v) {
			err = a.downloadVoice(ctx, v)
		}
		a.mu.Lock()
		a.vdl.Active, a.vdl.Phase = false, ""
		if err != nil {
			if errors.Is(err, context.Canceled) {
				a.vdl.Error = tr("скачивание отменено")
			} else {
				a.vdl.Error = err.Error()
			}
			logger.Printf("voice download failed: %v", err)
		} else if v != nil {
			a.vdl.Error = ""
			// the voice just downloaded is the one the user wants to hear (Supertonic: in every language it reads)
			a.chooseVoice(v)
		} else {
			a.vdl.Error = ""
		}
		a.mu.Unlock()
	}()
	return nil
}

func (a *App) downloadTTS(ctx context.Context, pkg ttsPackage, voiceID string) error {
	u := a.ttsURL(pkg)
	size, sum := pkg.Size, pkg.SHA256
	if ttsURLOverride != "" {
		size, sum = 0, ""
	}
	asset := path.Base(u)
	a.setVDL(func(d *DownloadState) {
		*d = DownloadState{Active: true, Item: "tts", Name: voiceID, Phase: "download", Total: size}
	})
	archive := filepath.Join(a.engineDir, asset)
	if err := a.fetchTo(ctx, u, archive, size, sum, a.setVDL); err != nil {
		return fmt.Errorf(tr("программа озвучки: %w"), err)
	}
	a.setVDL(func(d *DownloadState) { d.Phase = "extract" })
	top := strings.TrimSuffix(asset, ".tar.bz2")
	_ = os.RemoveAll(filepath.Join(a.engineDir, top))
	if err := untarbz2(archive, a.engineDir); err != nil {
		return fmt.Errorf(tr("распаковка программы озвучки: %w"), err)
	}
	exe := ""
	_ = filepath.WalkDir(filepath.Join(a.engineDir, top), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == ttsExeName() && exe == "" {
			exe = p
		}
		return nil
	})
	if exe == "" {
		return fmt.Errorf(tr("в архиве нет файла %s"), ttsExeName())
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(exe, 0o755)
	}
	rel, _ := filepath.Rel(a.engineDir, exe)
	meta, _ := json.MarshalIndent(ttsMeta{Version: pkg.Version, Exe: filepath.ToSlash(rel)}, "", "  ")
	if err := os.WriteFile(filepath.Join(a.engineDir, "tts.json"), meta, 0o644); err != nil {
		return err
	}
	_ = os.Remove(archive)
	logger.Printf("sherpa-onnx installed: %s", exe)
	return nil
}

func (a *App) downloadVoice(ctx context.Context, v *VoiceSpec) error {
	dir := a.voicesDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	a.setVDL(func(d *DownloadState) {
		*d = DownloadState{Active: true, Item: "voice", Name: v.ID, Phase: "download", Total: v.Size}
	})
	// the parts one after another; the progress counts all of them together
	var before int64
	for _, p := range voiceParts(v) {
		dest := a.partPath(v, p)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		// a part finished earlier (fetchTo keeps a file only after checking its size and SHA-256)
		if st, err := os.Stat(dest); err == nil && len(v.Parts) > 0 && st.Size() == p.Size {
			before += p.Size
			continue
		}
		var cur DownloadState
		base := before
		progress := func(f func(d *DownloadState)) {
			f(&cur)
			a.setVDL(func(d *DownloadState) {
				d.Phase, d.Speed, d.Done, d.Total = cur.Phase, cur.Speed, base+cur.Done, v.Size
			})
		}
		if err := a.fetchTo(ctx, p.URL, dest, p.Size, p.SHA256, progress); err != nil {
			if len(v.Parts) > 0 {
				return fmt.Errorf(tr("голос (%s): %w"), p.File, err)
			}
			return fmt.Errorf(tr("голос: %w"), err)
		}
		before += p.Size
	}
	a.setVDL(func(d *DownloadState) { d.Phase = "extract" })
	vd := a.voiceDir(v)
	_ = os.RemoveAll(vd)
	if len(v.Parts) == 0 {
		if err := untarbz2(a.partPath(v, voiceParts(v)[0]), dir); err != nil {
			return fmt.Errorf(tr("распаковка голоса: %w"), err)
		}
	} else {
		if err := os.MkdirAll(vd, 0o755); err != nil {
			return err
		}
		for _, p := range v.Parts {
			src := a.partPath(v, p)
			var err error
			if strings.HasSuffix(p.File, ".tar.bz2") {
				err = untarbz2(src, vd)
			} else {
				err = os.Rename(src, filepath.Join(vd, p.File))
			}
			if err != nil {
				return fmt.Errorf(tr("распаковка голоса: %w"), err)
			}
		}
	}
	if !a.voicePresent(v) {
		return fmt.Errorf(tr("в архиве нет файла %s"), v.Dir+"/"+v.Model)
	}
	a.removeVoiceDownloads(v)
	if len(v.Parts) == 0 {
		_ = os.Remove(a.partPath(v, voiceParts(v)[0]))
	}
	logger.Printf("voice installed: %s", v.Dir)
	return nil
}

// untarbz2 unpacks a .tar.bz2 archive into dest (no paths outside dest).
func untarbz2(archive, dest string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	return untar(bzip2.NewReader(f), dest)
}

// ---------------------------------------------------------------- speaking

var ttsSeq atomic.Int64

// ttsThreads: up to 4 threads; a phrase is short, most of the time goes to loading the voice.
func ttsThreads() int {
	n := runtime.NumCPU()
	if n > 4 {
		n = 4
	}
	if n < 1 {
		n = 1
	}
	return n
}

// ttsArgs are the arguments of sherpa-onnx-offline-tts for one phrase. Paths are relative to the voices folder
// (the working directory of the program) and contain only ASCII letters: on Windows a program reads its
// command line in the system code page, and the folder of the program may have any letters in its name.
// "--" ends the options, so a text that starts with "--" is still text.
func ttsArgs(v *VoiceSpec, text string, speed float64, out string) []string {
	var args []string
	if v.Engine == engineSupertonic {
		f := func(name string) string { return v.Dir + "/" + name }
		lang := v.Lang
		if v.Via != "" {
			lang = v.Via
		}
		args = []string{
			"--supertonic-duration-predictor=" + f("duration_predictor.int8.onnx"),
			"--supertonic-text-encoder=" + f("text_encoder.int8.onnx"),
			"--supertonic-vector-estimator=" + f("vector_estimator.int8.onnx"),
			"--supertonic-vocoder=" + f("vocoder.int8.onnx"),
			"--supertonic-tts-json=" + f("tts.json"),
			"--supertonic-unicode-indexer=" + f("unicode_indexer.bin"),
			"--supertonic-voice-style=" + f("voice.bin"),
			"--lang=" + lang,
		}
		return append(args,
			"--num-threads="+strconv.Itoa(ttsThreads()),
			"--sid="+strconv.Itoa(v.SID),
			"--speed="+strconv.FormatFloat(speed, 'f', 2, 64),
			"--output-filename="+out,
			"--", text,
		)
	}
	args = []string{
		"--vits-model=" + v.Dir + "/" + v.Model,
		"--vits-tokens=" + v.Dir + "/tokens.txt",
	}
	if v.Lexicon != "" {
		args = append(args, "--vits-lexicon="+v.Dir+"/"+v.Lexicon)
		if len(v.Rules) > 0 {
			rules := make([]string, len(v.Rules))
			for i, r := range v.Rules {
				rules[i] = v.Dir + "/" + r
			}
			args = append(args, "--tts-rule-fsts="+strings.Join(rules, ","))
		}
	} else {
		args = append(args, "--vits-data-dir="+v.Dir+"/espeak-ng-data")
	}
	return append(args,
		"--num-threads="+strconv.Itoa(ttsThreads()),
		"--sid="+strconv.Itoa(v.SID),
		"--speed="+strconv.FormatFloat(speed, 'f', 2, 64),
		"--output-filename="+out,
		"--", text,
	)
}

// synthesize speaks one phrase and returns the WAV file.
func (a *App) synthesize(ctx context.Context, exe string, v *VoiceSpec, text string, speed float64) ([]byte, error) {
	a.ttsMu.Lock() // one phrase at a time: the window asks for the next sentence while the current one sounds
	defer a.ttsMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if v.Espeak != "" { // reads with another espeak-ng voice: its own copy of the model
		name, err := a.espeakModel(v)
		if err != nil {
			logger.Printf("tts %s: %v", v.ID, err)
			return nil, fmt.Errorf(tr("не удалось прочитать текст вслух: %s"), err.Error())
		}
		c := *v
		c.Model = name
		v = &c
	}
	// 1.5: the program that keeps the voice in memory (ttsserver.go); sherpa-onnx-offline-tts when it is missing or fails
	if prog, lib := a.ttsServerProgram(exe); prog != "" {
		t0 := time.Now()
		wav, err := a.speakServer(ctx, prog, lib, v, text, speed)
		if err == nil {
			logger.Printf("tts %s: %d characters in %d ms (in memory)", v.ID, utf8.RuneCountInString(text), time.Since(t0).Milliseconds())
			return wav, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		logger.Printf("tts %s: the program with the voice in memory failed (%v); sherpa-onnx-offline-tts reads the phrase", v.ID, err)
	}
	dir := a.voicesDir()
	out := fmt.Sprintf("tts-%d-%d.wav", os.Getpid(), ttsSeq.Add(1))
	defer os.Remove(filepath.Join(dir, out))
	args := ttsArgs(v, text, speed, out)
	ctx, cancel := context.WithTimeout(ctx, ttsTimeout)
	defer cancel()
	run := func(prog string) (string, error) {
		cmd := exec.CommandContext(ctx, prog, args...)
		cmd.Dir = dir
		var buf bytes.Buffer
		cmd.Stdout, cmd.Stderr = &buf, &buf
		cmd.Env = engineEnv(filepath.Dir(prog))
		setChildAttrs(cmd)
		err := cmd.Run()
		return buf.String(), err
	}
	prog := exe
	a.mu.Lock()
	noUTF8 := a.ttsNoUTF8
	a.mu.Unlock()
	if runtime.GOOS == "windows" && !noUTF8 {
		if p, err := utf8Copy(exe); err == nil {
			prog = p
		} else {
			logger.Printf("tts: no UTF-8 copy of the program: %v", err)
		}
	}
	t0 := time.Now()
	output, err := run(prog)
	var exitErr *exec.ExitError
	if err != nil && prog != exe && ctx.Err() == nil && (!errors.As(err, &exitErr) || uint32(exitErr.ExitCode()) == sxsExitCode) {
		// the copy with the UTF-8 manifest did not start on this system: use the program as it is
		logger.Printf("tts: the UTF-8 copy did not start (%v), using the original program", err)
		a.mu.Lock()
		a.ttsNoUTF8 = true
		a.mu.Unlock()
		output, err = run(exe)
	}
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, errors.New(tr("чтение вслух не ответило за минуту"))
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		logger.Printf("tts failed: %v\n%s", err, lastLines(output, 20))
		return nil, fmt.Errorf(tr("не удалось прочитать текст вслух: %s"), lastLines(output, 3))
	}
	wav, err := os.ReadFile(filepath.Join(dir, out))
	if err != nil || len(wav) < 44 || string(wav[:4]) != "RIFF" {
		return nil, fmt.Errorf(tr("не удалось прочитать текст вслух: %s"), lastLines(output, 3))
	}
	logger.Printf("tts %s: %d characters in %d ms", v.ID, utf8.RuneCountInString(text), time.Since(t0).Milliseconds())
	return wav, nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// ---------------------------------------------------------------- Windows: the command line in UTF-8

// sherpa-onnx-offline-tts.exe reads its command line in the system code page, so on a German Windows a Russian
// text would arrive as question marks. Since Windows 10 1903 a program can ask for UTF-8 instead with
// activeCodePage in its manifest. utf8Copy writes a copy of the program whose embedded manifest says so; the
// manifest is replaced in place by one of the same length, so nothing else in the file moves.
const sxsExitCode uint32 = 0xC0150002 // the side-by-side configuration (the manifest) is not accepted

const utf8Manifest = `<?xml version='1.0' encoding='UTF-8' standalone='yes'?><assembly xmlns='urn:schemas-microsoft-com:asm.v1' manifestVersion='1.0'><application xmlns='urn:schemas-microsoft-com:asm.v3'><windowsSettings><activeCodePage xmlns='http://schemas.microsoft.com/SMI/2019/WindowsSettings'>UTF-8</activeCodePage></windowsSettings></application></assembly>`

// patchManifestUTF8 returns the program with its manifest replaced by utf8Manifest (padded with spaces to the
// same length), or false if the program has no single plain manifest with enough room.
func patchManifestUTF8(b []byte) ([]byte, bool) {
	start := bytes.Index(b, []byte("<?xml"))
	open := bytes.Index(b, []byte("<assembly"))
	if start < 0 || open < start || open-start > 200 || bytes.Count(b, []byte("<assembly")) != 1 {
		return nil, false
	}
	end := bytes.Index(b[open:], []byte("</assembly>"))
	if end < 0 {
		return nil, false
	}
	end += open + len("</assembly>")
	old := b[start:end]
	if bytes.Contains(old, []byte("activeCodePage")) || len(utf8Manifest) > len(old) || bytes.IndexByte(old, 0) >= 0 {
		return nil, false
	}
	out := append([]byte{}, b...)
	copy(out[start:end], utf8Manifest+strings.Repeat(" ", len(old)-len(utf8Manifest)))
	return out, true
}

// utf8Copy returns the path of the UTF-8 copy of the program next to it, writing it when needed.
func utf8Copy(exe string) (string, error) {
	dst := strings.TrimSuffix(exe, filepath.Ext(exe)) + "-utf8" + filepath.Ext(exe)
	src, err := os.Stat(exe)
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(dst); err == nil && st.Size() == src.Size() && !st.ModTime().Before(src.ModTime()) {
		return dst, nil
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		return "", err
	}
	nb, ok := patchManifestUTF8(b)
	if !ok {
		return "", errors.New("no manifest to patch")
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, nb, 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return dst, nil
}

// ---------------------------------------------------------------- another espeak-ng voice

// espeakModelName is the copy of the voice's model that reads with v.Espeak: it_IT-paola-medium-la.onnx.
func espeakModelName(v *VoiceSpec) string {
	return strings.TrimSuffix(v.Model, ".onnx") + "-" + v.Espeak + ".onnx"
}

// patchEspeakVoice writes voice into the "voice" entries of the model's metadata (ONNX metadata_props: the key
// "voice", then the value — two lowercase letters for every Piper voice). The new value has the length of the old
// one, so nothing else in the file moves. It returns how many entries were changed.
func patchEspeakVoice(b []byte, voice string) int {
	key := []byte("\n\x05voice\x12")
	n := 0
	for i := 0; i < len(b); {
		j := bytes.Index(b[i:], key)
		if j < 0 {
			break
		}
		k := i + j + len(key)
		if k < len(b) && int(b[k]) == len(voice) && k+1+len(voice) <= len(b) && lowerASCII(b[k+1:k+1+len(voice)]) {
			copy(b[k+1:], voice)
			n++
		}
		i = k
	}
	return n
}

func lowerASCII(b []byte) bool {
	for _, c := range b {
		if c < 'a' || c > 'z' {
			return false
		}
	}
	return len(b) > 0
}

// espeakModel makes, once, the copy of the voice's model that reads with v.Espeak (about 63 MB for Paola) and
// returns its file name. Caller holds a.ttsMu.
func (a *App) espeakModel(v *VoiceSpec) (string, error) {
	name := espeakModelName(v)
	dst := filepath.Join(a.voiceDir(v), name)
	if st, err := os.Stat(dst); err == nil && st.Size() > 0 {
		return name, nil
	}
	b, err := os.ReadFile(filepath.Join(a.voiceDir(v), v.Model))
	if err != nil {
		return "", err
	}
	if patchEspeakVoice(b, v.Espeak) == 0 {
		return "", fmt.Errorf("%s: no espeak-ng voice in the model", v.Model)
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	logger.Printf("voice %s: made %s (espeak-ng voice %s)", v.ID, name, v.Espeak)
	return name, nil
}

// sameVoiceDir: the voice id is another entry of the same folder (the two pronunciations of Latin).
func sameVoiceDir(id string, v *VoiceSpec) bool {
	o := findVoice(id)
	return o != nil && o.Dir == v.Dir
}

// ---------------------------------------------------------------- HTTP

func (a *App) ttsRoutes(mux *http.ServeMux) {
	// download a voice (and, the first time, sherpa-onnx); a downloaded voice is chosen for its language
	mux.HandleFunc("/api/voice", a.post(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ID string }
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req)
		v := findVoice(req.ID)
		if v == nil {
			jsonError(w, 400, tr("неизвестный голос"))
			return
		}
		a.mu.Lock()
		present := a.voicePresent(v) && a.ttsExe() != ""
		if present {
			a.chooseVoice(v)
		}
		a.mu.Unlock()
		if !present {
			if err := a.startVoiceDownload(v); err != nil {
				jsonError(w, 409, err.Error())
				return
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	}))
	// only the sherpa-onnx program: for voices that are in models/voices already (copied from another computer)
	mux.HandleFunc("/api/tts-program", a.post(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		present := a.ttsExe() != ""
		a.mu.Unlock()
		if !present {
			if err := a.startVoiceDownload(nil); err != nil {
				jsonError(w, 409, err.Error())
				return
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	}))
	// the Supertonic speaker (0–9: female F1–F5, male M1–M5) for every language it reads
	mux.HandleFunc("/api/voice-speaker", a.post(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Speaker *int `json:"speaker"`
		}
		err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req)
		if err != nil || req.Speaker == nil || *req.Speaker < 0 || *req.Speaker >= supertonicSpeakers {
			jsonError(w, 400, tr("неверное значение настройки"))
			return
		}
		sp := *req.Speaker
		a.mu.Lock()
		a.cfg.SupertonicSpeaker = &sp
		a.saveConfig(a.cfg)
		a.mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true, "speaker": *req.Speaker})
	}))
	mux.HandleFunc("/api/voice-cancel", a.post(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		if a.vdlCancel != nil && a.vdl.Active {
			a.vdlCancel()
		}
		a.mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true})
	}))
	mux.HandleFunc("/api/voice/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			jsonError(w, 405, "method not allowed")
			return
		}
		v := findVoice(strings.TrimPrefix(r.URL.Path, "/api/voice/"))
		if v == nil {
			jsonError(w, 404, tr("неизвестный голос"))
			return
		}
		a.mu.Lock()
		busy := a.vdl.Active && a.vdl.Name != "" && (a.vdl.Name == v.ID || sameVoiceDir(a.vdl.Name, v)) // two entries may share a folder
		a.mu.Unlock()
		if busy {
			jsonError(w, 409, tr("этот голос сейчас скачивается"))
			return
		}
		a.ttsMu.Lock()                        // not while it speaks
		a.stopTTSServer("a voice is deleted") // 1.5: the program may hold the voice's files open (Windows)
		err := os.RemoveAll(a.voiceDir(v))
		a.ttsMu.Unlock()
		if err != nil {
			jsonError(w, 500, tr("не удалось удалить файл: ")+err.Error())
			return
		}
		a.removeVoiceDownloads(v)
		a.mu.Lock()
		// every language whose voice was in that folder (Supertonic: all of its languages; Paola: Latin and Italian)
		changed := false
		for l, id := range a.cfg.Voices {
			if id == v.ID || sameVoiceDir(id, v) {
				delete(a.cfg.Voices, l)
				changed = true
			}
		}
		if changed {
			a.saveConfig(a.cfg)
		}
		a.mu.Unlock()
		logger.Printf("voice deleted: %s", v.Dir)
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	// speak a text in a language with the voice chosen for it; the answer is a WAV file
	// 1.5: the menu «Память» — the voice leaves the memory now (it is loaded again with the next phrase)
	mux.HandleFunc("/api/tts-unload", a.post(func(w http.ResponseWriter, r *http.Request) {
		a.unloadVoice("the menu «Память»")
		writeJSON(w, 200, map[string]any{"ok": true})
	}))
	mux.HandleFunc("/api/tts", a.post(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Lang  string  `json:"lang"`
			Text  string  `json:"text"`
			Speed float64 `json:"speed"`
			Voice string  `json:"voice"` // a voice of that language instead of the chosen one (the sample of a Supertonic speaker)
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			jsonError(w, 400, tr("неверный запрос"))
			return
		}
		text := strings.TrimSpace(req.Text)
		if text == "" {
			jsonError(w, 400, tr("нет текста для чтения"))
			return
		}
		if utf8.RuneCountInString(text) > ttsMaxChars {
			jsonError(w, 400, tr("слишком длинный текст для чтения вслух"))
			return
		}
		a.mu.Lock()
		exe := a.ttsExe()
		v := findVoice(a.activeVoiceID(req.Lang))
		if req.Voice != "" {
			v = findVoice(req.Voice)
			if v != nil && (v.Lang != req.Lang || !a.voicePresent(v)) {
				v = nil
			}
		}
		if v != nil && v.Engine == engineSupertonic {
			v.SID = a.supertonicSpeaker() // findVoice returns a copy
		}
		a.mu.Unlock()
		if exe == "" || v == nil {
			jsonError(w, 409, tr("для этого языка нет скачанного голоса"))
			return
		}
		wav, err := a.synthesize(r.Context(), exe, v, respellFor(v, text), voiceSpeed(v, req.Speed))
		if err != nil {
			if r.Context().Err() != nil {
				return // the window does not need it any more
			}
			jsonError(w, 500, err.Error())
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Voice", v.ID)
		_, _ = w.Write(wav)
	}))
}

// cleanTTSLeftovers removes WAV files of phrases a previous run did not finish.
func (a *App) cleanTTSLeftovers() {
	files, _ := filepath.Glob(filepath.Join(a.voicesDir(), "tts-*.wav"))
	for _, f := range files {
		_ = os.Remove(f)
	}
}
