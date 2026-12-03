package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"reflect"
	"strings"
	"testing"
)

func supertonicVoice(lang string) *VoiceSpec {
	for i := range voiceSpecs {
		if voiceSpecs[i].Engine == engineSupertonic && voiceSpecs[i].Lang == lang {
			v := voiceSpecs[i]
			return &v
		}
	}
	return nil
}

// English names in a text of another script are read in English by the same voice; elsewhere the phrase is one piece.
func TestTTSPieces(t *testing.T) {
	ru := supertonicVoice("ru")
	for _, c := range []struct {
		text string
		want []ttsPiece
	}{
		{"Я пишу на Python и C++.", []ttsPiece{{"ru", "Я пишу на"}, {"en", "Python"}, {"ru", "и"}, {"en", "C plus plus."}}},
		{"Обычная фраза без латиницы.", []ttsPiece{{"ru", "Обычная фраза без латиницы."}}},
		{"Microsoft Windows 11 вышла в 2021 году.", []ttsPiece{{"en", "Microsoft Windows"}, {"ru", "11 вышла в 2021 году."}}},
		{"«Node.js» и Wi-Fi — тоже имена.", []ttsPiece{{"en", "«Node.js»"}, {"ru", "и"}, {"en", "Wi-Fi —"}, {"ru", "тоже имена."}}},
		{"Пишите на C# или F#, а не на .NET?", []ttsPiece{{"ru", "Пишите на"}, {"en", "C sharp"}, {"ru", "или"}, {"en", "F sharp,"}, {"ru", "а не на"}, {"en", "dot NET?"}}},
		{"Python", []ttsPiece{{"en", "Python"}}},
		{"5 GB памяти", []ttsPiece{{"ru", "5"}, {"en", "GB"}, {"ru", "памяти"}}},
	} {
		if got := ttsPieces(ru, c.text); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q:\n got %q\nwant %q", c.text, got, c.want)
		}
	}
	// Japanese: the Latin word apart; German (Latin letters): one piece; a Piper voice: one piece
	if got := ttsPieces(supertonicVoice("ja"), "WindowsとmacOSで動きます。"); len(got) != 4 || got[0] != (ttsPiece{"en", "Windows"}) || got[2] != (ttsPiece{"en", "macOS"}) || got[1].Lang != "ja" {
		t.Errorf("Japanese: %q", got)
	}
	if got := ttsPieces(supertonicVoice("de"), "Ich schreibe in Python."); len(got) != 1 || got[0].Lang != "de" {
		t.Errorf("German: %q", got)
	}
	piper := &VoiceSpec{ID: "ru-dmitri", Lang: "ru", Engine: ""}
	if got := ttsPieces(piper, "Я пишу на Python."); len(got) != 1 || got[0] != (ttsPiece{"-", "Я пишу на Python."}) {
		t.Errorf("Piper: %q", got)
	}
}

// The pieces are joined with the silence between them cut down; the start of the first and the end of the last stay.
func TestJoinPieces(t *testing.T) {
	rate := 1000
	piece := func(lead, voiced, trail int) []int16 {
		p := make([]int16, lead+voiced+trail)
		for i := lead; i < lead+voiced; i++ {
			p[i] = 8000
		}
		return p
	}
	a, b := piece(300, 200, 400), piece(250, 100, 500)
	out := joinPieces([][]int16{a, b}, rate)
	// a: its start (300) + speech (200) + 30 ms; the gap 80 ms; b: 30 ms + speech (100) + its end (500)
	if want := 300 + 200 + 30 + 80 + 30 + 100 + 500; len(out) != want {
		t.Errorf("joined: %d samples, want %d", len(out), want)
	}
	if one := joinPieces([][]int16{a}, rate); len(one) != len(a) {
		t.Errorf("one piece changed: %d", len(one))
	}
	silent := make([]int16, 100)
	if out := joinPieces([][]int16{a, silent, b}, rate); len(out) != 300+200+30+80+30+100+500 {
		t.Errorf("a silent piece is skipped: %d", len(out))
	}
	if lo, hi := speechBounds([]int16{0, 10, -9000, 5, 9000, 0}); lo != 2 || hi != 5 {
		t.Errorf("bounds %d %d", lo, hi)
	}
}

func TestWavFile(t *testing.T) {
	w := wavFile([]int16{1, -2, 32767}, 44100)
	if len(w) != 44+6 || string(w[:4]) != "RIFF" || string(w[8:16]) != "WAVEfmt " || string(w[36:40]) != "data" {
		t.Fatalf("header: %q", w[:44])
	}
	if binary.LittleEndian.Uint32(w[24:]) != 44100 || binary.LittleEndian.Uint32(w[40:]) != 6 || binary.LittleEndian.Uint32(w[4:]) != 42 {
		t.Errorf("sizes: %v", w[:44])
	}
	if !bytes.Equal(w[44:], []byte{1, 0, 0xfe, 0xff, 0xff, 0x7f}) {
		t.Errorf("samples: %v", w[44:])
	}
}

// The voice's options for the program: those of sherpa-onnx-offline-tts without the phrase, speaker, speed, language
// and file.
func TestTTSVoiceArgs(t *testing.T) {
	st := ttsVoiceArgs(supertonicVoice("ru"))
	if len(st) != 7 || !strings.HasPrefix(st[0], "--supertonic-duration-predictor=") || strings.Contains(strings.Join(st, " "), "--lang") {
		t.Errorf("Supertonic: %q", st)
	}
	if ttsLang(supertonicVoice("ru")) != "ru" || ttsLang(&VoiceSpec{Lang: "la", Via: "it"}) != "-" {
		t.Errorf("languages")
	}
	pv := &VoiceSpec{ID: "x", Lang: "ru", Dir: "vits-x", Model: "x.onnx"}
	if got := ttsVoiceArgs(pv); !reflect.DeepEqual(got, []string{"--vits-model=vits-x/x.onnx", "--vits-tokens=vits-x/tokens.txt", "--vits-data-dir=vits-x/espeak-ng-data"}) {
		t.Errorf("Piper: %q", got)
	}
}

// An answer of ttranslator-tts: the line, the speech and the hash line. Speech that came damaged — as on Windows
// before 03.12.2026, when the output was in text mode and every byte 0x0A of the speech became 0x0D 0x0A — is
// refused (the launcher reads the phrase with sherpa-onnx-offline-tts and does not use the program for a while).
func TestTTSAnswer(t *testing.T) {
	pcm := []int16{0x0a, -1, 0x0a0a, 300, 0}
	var raw bytes.Buffer
	_ = binary.Write(&raw, binary.LittleEndian, pcm)
	h := fnv.New32a()
	h.Write(raw.Bytes())
	answer := func(id string, speech []byte, hash uint32) []byte {
		var b bytes.Buffer
		fmt.Fprintf(&b, "%s\tok\t%d\t44100\n", id, len(pcm))
		b.Write(speech)
		fmt.Fprintf(&b, "%s\tend\t%08x\n", id, hash)
		return b.Bytes()
	}
	read := func(data []byte, id string) ttsAnswer {
		s := &ttsServer{out: bufio.NewReader(bytes.NewReader(data))}
		return s.read(id)
	}
	good := answer("7", raw.Bytes(), h.Sum32())
	if r := read(good, "7"); r.err != nil || r.rate != 44100 || !reflect.DeepEqual(r.pcm, pcm) {
		t.Fatalf("a good answer: %v %d %v", r.err, r.rate, r.pcm)
	}
	// text mode: every line end — in the lines and in the speech — written as \r\n
	textMode := bytes.ReplaceAll(good, []byte("\n"), []byte("\r\n"))
	if r := read(textMode, "7"); r.err == nil || !strings.Contains(r.err.Error(), "damaged") {
		t.Errorf("speech of a text-mode output must be refused: %v", r.err)
	}
	if r := read(answer("7", raw.Bytes(), h.Sum32()+1), "7"); r.err == nil || !strings.Contains(r.err.Error(), "damaged") {
		t.Errorf("a wrong hash must be refused: %v", r.err)
	}
	var reply ttsReply
	if r := read([]byte("8\terror\tno speech was generated\n"), "8"); !errors.As(r.err, &reply) || reply.msg != "no speech was generated" {
		t.Errorf("an error answer of the program: %v", r.err)
	}
	if r := read(good, "8"); r.err == nil || !strings.Contains(r.err.Error(), "a wrong answer") {
		t.Errorf("an answer to another phrase: %v", r.err)
	}
}
