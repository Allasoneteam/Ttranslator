package main

// The reading-aloud program that keeps the voice in memory (1.5, "option A" of the author's choice of 02.12.2026):
// ttranslator-tts (source/tts) loads a voice once and then reads phrase after phrase, so a phrase no longer waits for
// sherpa-onnx-offline-tts to start and load the voice (about a second each time). The launcher starts it with the
// first phrase and keeps it while texts are read aloud; it stops after ttsIdle without a phrase, from the menu
// «Память» (/api/tts-unload), when another voice is chosen and when the launcher exits. One program serves every
// language of Supertonic 3 (the language goes with each phrase) and every speaker.
//
// Without the program (a folder of an older version, a build without a C compiler) or when it does not start or
// answers wrongly, every phrase is read by sherpa-onnx-offline-tts as before (synthesize).
//
// English names (1.5, the author's wish): in a text of a language written in another script (Russian, Greek,
// Arabic, Hindi, Japanese, Korean) a Supertonic voice reads the words in Latin letters — Python, C++, Windows —
// in English: the phrase is read in pieces by the same voice and joined (ttsPieces, joinPieces).

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	ttsIdle      = 10 * time.Minute // the voice leaves the memory after this time without a phrase
	ttsLoadLimit = 60 * time.Second // loading a voice (a slow disk, a slow processor)
)

var ttsIdleOverride time.Duration // tests: TDOC_TTS_IDLE (seconds)

// ttsFailed: when the program did not start with a voice (key of ttsServer) or its answers came damaged; it is not
// tried again for ttsIdle (sherpa-onnx-offline-tts reads meanwhile). Under App.ttsMu.
var ttsFailed = map[string]time.Time{}

// ttsProtocol is the version of the program's answers the launcher understands (the 4th field of "ready"): 2 — each
// answer ends with the hash of its speech (1.5, after the noise of 03.12.2026 on Windows).
const ttsProtocol = "2"

// ttsReply is an "error" answer of the program: the program is fine, only this phrase was not read.
type ttsReply struct{ msg string }

func (e ttsReply) Error() string { return e.msg }

// ttsServerName is the program in the program folder (on Android — next to the sherpa-onnx library in the app's
// folder of libraries, as libttranslator-tts.so).
func ttsServerName() string {
	switch {
	case isAndroid:
		return "libttranslator-tts.so"
	case runtime.GOOS == "windows":
		return "ttranslator-tts.exe"
	case runtime.GOOS == "linux":
		return "ttranslator-tts-linux"
	}
	return "ttranslator-tts"
}

// ttsLibName is the C API library of sherpa-onnx.
func ttsLibName() string {
	switch runtime.GOOS {
	case "windows":
		return "sherpa-onnx-c-api.dll"
	case "darwin":
		return "libsherpa-onnx-c-api.dylib"
	}
	return "libsherpa-onnx-c-api.so"
}

// ttsServer is a running ttranslator-tts with one voice.
type ttsServer struct {
	key     string // program, library and the voice's options: another voice needs another program
	voiceID string // for the menu «Память»
	cmd     *exec.Cmd
	in      io.WriteCloser
	out     *bufio.Reader
	errLog  *tailBuffer
	done    chan struct{} // closed when the process has ended
	seq     int
	last    time.Time
	pending chan struct{} // the answer to a phrase the window no longer wanted is still coming (closed when read)
}

// ttsAnswer is the program's answer to a phrase.
type ttsAnswer struct {
	pcm  []int16
	rate int
	err  error
}

// ttsServerProgram returns ttranslator-tts and the library of sherpa-onnx for it, or "" when one of them is missing.
// exe is the installed sherpa-onnx-offline-tts (its folder has the library: lib/ next to bin/ on Windows, Linux and
// macOS, the same folder on Android).
func (a *App) ttsServerProgram(exe string) (prog, lib string) {
	if v := os.Getenv("TDOC_TTS_SERVER"); v == "off" {
		return "", ""
	} else if v != "" {
		prog = v
	} else if isAndroid {
		prog = filepath.Join(filepath.Dir(exe), ttsServerName())
	} else {
		dir := a.binDir
		if dir == "" {
			dir = a.root
		}
		prog = filepath.Join(dir, ttsServerName())
	}
	st, err := os.Stat(prog)
	if err != nil || st.IsDir() {
		return "", ""
	}
	ensureExecutable(prog, st)
	for _, p := range []string{filepath.Join(filepath.Dir(exe), ttsLibName()), filepath.Join(filepath.Dir(exe), "..", "lib", ttsLibName())} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return prog, filepath.Clean(p)
		}
	}
	return "", ""
}

// ttsVoiceArgs are the voice's options for ttranslator-tts: those of ttsArgs without the phrase, the speaker, the
// speed, the language and the output file (they go with each phrase).
func ttsVoiceArgs(v *VoiceSpec) []string {
	var args []string
	for _, x := range ttsArgs(v, "", 1, "") {
		switch {
		case x == "--", x == "",
			strings.HasPrefix(x, "--sid="), strings.HasPrefix(x, "--speed="), strings.HasPrefix(x, "--lang="),
			strings.HasPrefix(x, "--output-filename="), strings.HasPrefix(x, "--num-threads="):
			continue
		}
		args = append(args, x)
	}
	return args
}

// ttsLang is the language a phrase of the voice is read in ("-": a voice of one language).
func ttsLang(v *VoiceSpec) string {
	if v.Engine != engineSupertonic {
		return "-"
	}
	if v.Via != "" {
		return v.Via
	}
	return v.Lang
}

// speakServer reads a phrase with ttranslator-tts and returns the WAV file. Caller holds a.ttsMu.
func (a *App) speakServer(ctx context.Context, prog, lib string, v *VoiceSpec, text string, speed float64) ([]byte, error) {
	args := ttsVoiceArgs(v)
	key := prog + "\x00" + lib + "\x00" + strings.Join(args, "\x00")
	s := a.ttsSrv
	if s != nil && s.key != key {
		a.stopTTSServer("another voice")
		s = nil
	}
	if s != nil {
		select {
		case <-s.done:
			logger.Printf("tts program: it had ended: %s", lastLines(s.errLog.String(), 3))
			a.stopTTSServer("")
			s = nil
		default:
		}
	}
	if s == nil {
		// a program that failed is not tried again for a while: it may hang until ttsLoadLimit, or damage the speech
		if t, ok := ttsFailed[key]; ok && time.Since(t) < ttsIdle {
			return nil, errors.New("the voice program failed a short while ago")
		}
		var err error
		if s, err = a.startTTSServer(prog, lib, args, key, v.ID); err != nil {
			ttsFailed[key] = time.Now()
			return nil, err
		}
		delete(ttsFailed, key)
	}
	pieces := ttsPieces(v, text)
	audio := make([][]int16, 0, len(pieces))
	rate := 0
	for _, p := range pieces {
		pcm, r, err := s.say(ctx, p.Lang, v.SID, speed, p.Text)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err() // the window no longer needs it; the program finishes the phrase and stays
			}
			var reply ttsReply
			if errors.As(err, &reply) { // the program could not read this phrase, but it is fine
				return nil, err
			}
			logger.Printf("tts program: %v — sherpa-onnx-offline-tts reads for %s\n%s", err, ttsIdle, lastLines(s.errLog.String(), 10))
			ttsFailed[key] = time.Now()
			a.stopTTSServer("")
			return nil, err
		}
		rate = r
		audio = append(audio, pcm)
	}
	s.last = time.Now()
	a.touchTTSServer(s)
	if len(pieces) > 1 {
		langs := make([]string, len(pieces))
		for i, p := range pieces {
			langs[i] = p.Lang
		}
		logger.Printf("tts %s: %d pieces (%s)", v.ID, len(pieces), strings.Join(langs, " "))
	}
	return wavFile(joinPieces(audio, rate), rate), nil
}

// startTTSServer starts ttranslator-tts with a voice and waits until the voice is loaded. Caller holds a.ttsMu.
func (a *App) startTTSServer(prog, lib string, args []string, key, voiceID string) (*ttsServer, error) {
	full := append([]string{"--lib=" + lib, "--num-threads=" + strconv.Itoa(ttsThreads())}, args...)
	cmd := exec.Command(prog, full...)
	cmd.Dir = a.voicesDir()
	cmd.Env = engineEnv(filepath.Dir(lib))
	setChildAttrs(cmd)
	s := &ttsServer{key: key, voiceID: voiceID, cmd: cmd, errLog: &tailBuffer{}, done: make(chan struct{})}
	cmd.Stderr = s.errLog
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	t0 := time.Now()
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	attachChild(cmd) // Windows: it ends together with the launcher
	go func() { _ = cmd.Wait(); close(s.done) }()
	s.in, s.out = in, bufio.NewReaderSize(out, 1<<16)
	line, err := s.readLine(ttsLoadLimit) // not cut short by the window: the next phrase needs the voice anyway
	f := strings.Split(line, "\t")
	if err == nil && len(f) >= 2 && f[0] == "ready" && (len(f) < 4 || f[3] != ttsProtocol) {
		err = fmt.Errorf("its answers are of another version (%q, the launcher needs %s)", line, ttsProtocol)
	}
	if err != nil || len(f) < 2 || f[0] != "ready" {
		s.kill()
		if err == nil {
			msg := strings.TrimSpace(strings.Join(f, " "))
			if len(f) >= 2 && f[0] == "error" {
				msg = strings.TrimSpace(strings.Join(f[1:], " "))
			}
			err = errors.New(msg)
		}
		logger.Printf("tts program did not start: %v\n%s", err, lastLines(s.errLog.String(), 10))
		return nil, fmt.Errorf("the voice program did not start: %v", err)
	}
	logger.Printf("tts program: %s loaded in %d ms (pid %d)", voiceID, time.Since(t0).Milliseconds(), cmd.Process.Pid)
	a.ttsSrv = s
	a.mu.Lock()
	a.ttsLoaded = voiceID
	a.mu.Unlock()
	return s, nil
}

// readLine reads the first line of the program (its voice is loaded), waiting at most limit; the program is stopped
// when it does not answer in time.
func (s *ttsServer) readLine(limit time.Duration) (string, error) {
	type res struct {
		line string
		err  error
	}
	ch := make(chan res, 1)
	go func() {
		l, err := s.out.ReadString('\n')
		ch <- res{strings.TrimRight(l, "\r\n"), err}
	}()
	t := time.NewTimer(limit)
	defer t.Stop()
	select {
	case r := <-ch:
		return r.line, r.err
	case <-t.C:
		s.kill()
		return "", errors.New("no answer in time")
	}
}

// say reads one piece: the samples (16-bit) and their rate. A phrase the window stops waiting for is still read to
// the end (in the background): the program keeps its voice, and the next phrase waits for that answer first.
func (s *ttsServer) say(ctx context.Context, lang string, sid int, speed float64, text string) ([]int16, int, error) {
	if s.pending != nil {
		select {
		case <-s.pending:
			s.pending = nil
		case <-time.After(ttsTimeout):
			s.kill()
			return nil, 0, errors.New("no answer in time")
		}
	}
	text = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, text)
	s.seq++
	id := strconv.Itoa(s.seq)
	if _, err := fmt.Fprintf(s.in, "%s\t%s\t%d\t%.2f\t%s\n", id, lang, sid, speed, text); err != nil {
		return nil, 0, err
	}
	ch := make(chan ttsAnswer, 1)
	go func() { ch <- s.read(id) }()
	t := time.NewTimer(ttsTimeout)
	defer t.Stop()
	select {
	case r := <-ch:
		return r.pcm, r.rate, r.err
	case <-ctx.Done():
		done := make(chan struct{})
		go func() { <-ch; close(done) }()
		s.pending = done
		return nil, 0, ctx.Err()
	case <-t.C:
		s.kill()
		return nil, 0, errors.New("no answer in time")
	}
}

// read reads the answer to the phrase id: a line and the speech.
func (s *ttsServer) read(id string) ttsAnswer {
	line, err := s.out.ReadString('\n')
	if err != nil {
		return ttsAnswer{err: err}
	}
	line = strings.TrimRight(line, "\r\n")
	f := strings.Split(line, "\t")
	if len(f) >= 3 && f[0] == id && f[1] == "error" {
		return ttsAnswer{err: ttsReply{f[2]}}
	}
	if len(f) != 4 || f[0] != id || f[1] != "ok" {
		return ttsAnswer{err: fmt.Errorf("a wrong answer: %q", clipBytes(line, 80))}
	}
	n, err1 := strconv.Atoi(f[2])
	rate, err2 := strconv.Atoi(f[3])
	if err1 != nil || err2 != nil || n <= 0 || n > 48000*600 || rate < 8000 || rate > 192000 {
		return ttsAnswer{err: fmt.Errorf("a wrong answer: %q", clipBytes(line, 80))}
	}
	buf := make([]byte, 2*n)
	if _, err := io.ReadFull(s.out, buf); err != nil {
		return ttsAnswer{err: err}
	}
	// the hash of the speech: damaged speech (bytes added or lost on the way) is not played
	end, err := s.out.ReadString('\n')
	if err != nil {
		return ttsAnswer{err: err}
	}
	h := fnv.New32a()
	h.Write(buf)
	if want := fmt.Sprintf("%s\tend\t%08x", id, h.Sum32()); strings.TrimRight(end, "\r\n") != want {
		return ttsAnswer{err: fmt.Errorf("the speech came damaged (%q, wanted %q)", clipBytes(end, 60), want)}
	}
	pcm := make([]int16, n)
	for i := range pcm {
		pcm[i] = int16(binary.LittleEndian.Uint16(buf[2*i:]))
	}
	return ttsAnswer{pcm: pcm, rate: rate}
}

// clipBytes: the start of a string for the log.
func clipBytes(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

func (s *ttsServer) kill() {
	if s.in != nil {
		_ = s.in.Close()
	}
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
}

// stopTTSServer ends the program (its voice leaves the memory). why: for the log ("" — say nothing). Caller holds
// a.ttsMu.
func (a *App) stopTTSServer(why string) {
	s := a.ttsSrv
	if s == nil {
		return
	}
	a.ttsSrv = nil
	_ = s.in.Close() // the program ends at the end of its input
	select {
	case <-s.done:
	case <-time.After(2 * time.Second):
		s.kill()
	}
	if why != "" {
		logger.Printf("tts program stopped (%s): %s leaves the memory", why, s.voiceID)
	}
	a.mu.Lock()
	a.ttsLoaded = ""
	a.mu.Unlock()
}

// unloadVoice ends the program with the voice (the menu «Память», exit).
func (a *App) unloadVoice(why string) {
	a.ttsMu.Lock()
	defer a.ttsMu.Unlock()
	a.stopTTSServer(why)
}

// touchTTSServer: the voice stays ttsIdle after the last phrase.
func (a *App) touchTTSServer(s *ttsServer) {
	idle := ttsIdle
	if ttsIdleOverride > 0 {
		idle = ttsIdleOverride
	}
	time.AfterFunc(idle+50*time.Millisecond, func() {
		a.ttsMu.Lock()
		defer a.ttsMu.Unlock()
		if a.ttsSrv == s && time.Since(s.last) >= idle {
			a.stopTTSServer(fmt.Sprintf("%s without a phrase", idle))
		}
	})
}

// ---------------------------------------------------------------- English names

type ttsPiece struct{ Lang, Text string }

// ttsLatinLangs: the languages of Supertonic 3 written in another script — Latin letters in their texts are almost
// always names and abbreviations (in German, Spanish and other languages written in Latin letters they cannot be told
// from the language's own words).
var ttsLatinLangs = map[string]bool{"ru": true, "el": true, "ar": true, "hi": true, "ja": true, "ko": true}

// a run of words in Latin letters (with digits, and C++, C#, .NET, Node.js, Wi-Fi, don't inside), words apart by
// spaces only
var latinRun = regexp.MustCompile(`(?:\.?[A-Za-z][A-Za-z0-9]*(?:[.'’\-][A-Za-z0-9]+)*[+#]*)(?:[ \x{00A0}]+\.?[A-Za-z][A-Za-z0-9]*(?:[.'’\-][A-Za-z0-9]+)*[+#]*)*`)

// ttsPieces splits a phrase into pieces of its language and of English (one piece: the phrase as it is).
func ttsPieces(v *VoiceSpec, text string) []ttsPiece {
	lang := ttsLang(v)
	one := []ttsPiece{{lang, text}}
	if v.Engine != engineSupertonic || !ttsLatinLangs[lang] {
		return one
	}
	locs := latinRun.FindAllStringIndex(text, -1)
	if len(locs) == 0 {
		return one
	}
	var pieces []ttsPiece
	add := func(l, t string) {
		// punctuation and spaces at the start go with the piece before (a comma, a closing quote)
		if k := strings.IndexFunc(t, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }); k > 0 && len(pieces) > 0 {
			pieces[len(pieces)-1].Text += t[:k]
			t = t[k:]
		}
		if !hasLetterOrDigit(t) { // only punctuation: with the piece before (or after, at the start)
			if len(pieces) > 0 {
				pieces[len(pieces)-1].Text += t
			} else if strings.TrimSpace(t) != "" {
				pieces = append(pieces, ttsPiece{l, t})
			}
			return
		}
		if len(pieces) > 0 && pieces[len(pieces)-1].Lang == l {
			pieces[len(pieces)-1].Text += t
			return
		}
		if len(pieces) > 0 && !hasLetterOrDigit(pieces[len(pieces)-1].Text) { // a leading «—» or quote
			t = pieces[len(pieces)-1].Text + t
			pieces = pieces[:len(pieces)-1]
		}
		pieces = append(pieces, ttsPiece{l, t})
	}
	at := 0
	for _, loc := range locs {
		add(lang, text[at:loc[0]])
		add("en", englishSpelling(text[loc[0]:loc[1]]))
		at = loc[1]
	}
	add(lang, text[at:])
	for i := range pieces {
		pieces[i].Text = strings.TrimSpace(pieces[i].Text)
	}
	out := pieces[:0]
	for _, p := range pieces {
		if p.Text != "" {
			out = append(out, p)
		}
	}
	if len(out) <= 1 {
		if len(out) == 1 && out[0].Lang == "en" {
			return out // the whole phrase is in Latin letters
		}
		return one
	}
	return out
}

func hasLetterOrDigit(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// englishSpelling: what an English voice reads instead of the signs of names.
func englishSpelling(s string) string {
	r := strings.NewReplacer("C++", "C plus plus", "c++", "C plus plus", "C#", "C sharp", "F#", "F sharp", ".NET", "dot NET", ".Net", "dot NET")
	s = r.Replace(s)
	return strings.TrimRight(s, "+#")
}

// joinPieces joins the speech of the pieces of a phrase: the silence the voice leaves around each piece is cut down to
// a short pause between them (the start of the first piece and the end of the last stay as they are).
func joinPieces(audio [][]int16, rate int) []int16 {
	if len(audio) == 1 {
		return audio[0]
	}
	gap := make([]int16, rate*80/1000) // 80 ms
	margin := rate * 30 / 1000
	var out []int16
	for i, pcm := range audio {
		lo, hi := speechBounds(pcm)
		if lo >= hi { // nothing heard: skip the piece
			continue
		}
		if i == 0 {
			lo = 0
		} else {
			lo = max(lo-margin, 0)
		}
		if i == len(audio)-1 {
			hi = len(pcm)
		} else {
			hi = min(hi+margin, len(pcm))
		}
		if len(out) > 0 {
			out = append(out, gap...)
		}
		out = append(out, pcm[lo:hi]...)
	}
	if len(out) == 0 {
		return audio[0]
	}
	return out
}

// speechBounds: the first and the last sample louder than the silence (2 % of the loudest, at least 300 of 32767).
func speechBounds(pcm []int16) (int, int) {
	peak := 0
	for _, x := range pcm {
		peak = max(peak, abs(int(x)))
	}
	th := max(peak/50, 300)
	lo, hi := 0, len(pcm)
	for lo < hi && abs(int(pcm[lo])) < th {
		lo++
	}
	for hi > lo && abs(int(pcm[hi-1])) < th {
		hi--
	}
	return lo, hi
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// wavFile: 16-bit mono PCM in a WAV file.
func wavFile(pcm []int16, rate int) []byte {
	var b bytes.Buffer
	n := len(pcm) * 2
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+n))
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, binary.LittleEndian, uint32(16))
	_ = binary.Write(&b, binary.LittleEndian, uint16(1)) // PCM
	_ = binary.Write(&b, binary.LittleEndian, uint16(1)) // mono
	_ = binary.Write(&b, binary.LittleEndian, uint32(rate))
	_ = binary.Write(&b, binary.LittleEndian, uint32(rate*2))
	_ = binary.Write(&b, binary.LittleEndian, uint16(2))
	_ = binary.Write(&b, binary.LittleEndian, uint16(16))
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(n))
	_ = binary.Write(&b, binary.LittleEndian, pcm)
	return b.Bytes()
}
