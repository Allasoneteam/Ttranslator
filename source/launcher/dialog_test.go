package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 1.6: the settings of the conversation in a file next to the model (dialog.go)
func dialogTestApp(t *testing.T) (*App, func(method, path, body string) (int, map[string]any)) {
	t.Helper()
	a := testApp(t)
	a.root = t.TempDir()
	a.modelsDir = filepath.Join(a.root, "models")
	a.engineDir = filepath.Join(a.root, "engine", "linux-amd64")
	_ = os.MkdirAll(a.modelsDir, 0o755)
	_ = os.MkdirAll(a.engineDir, 0o755)
	a.cfg = defaultConfig()
	a.cfg.ActiveModel = "g4-e4b"
	a.pkg, _ = currentEnginePackage()
	a.engStatus = "stopped"
	h := a.routes()
	call := func(method, path, body string) (int, map[string]any) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Host = "127.0.0.1:8765"
		h.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	return a, call
}

func dialogPart(t *testing.T, st map[string]any, key string) map[string]any {
	t.Helper()
	m, ok := st[key].(map[string]any)
	if !ok {
		t.Fatalf("no %q in %v", key, st)
	}
	return m
}

func TestDialogFileNames(t *testing.T) {
	for _, c := range []struct{ file, want string }{
		{"gemma-4-E4B_q4_0-it.gguf", "gemma-4-E4B_q4_0-it.dialog.txt"},
		{"gemma-4-E2B-it-Q8_0.gguf", "gemma-4-E2B-it-Q8_0.dialog.txt"},
		{"My Model.Q4.gguf", "My Model.Q4.dialog.txt"},
	} {
		if got := dialogOwnFile(&ModelSpec{File: c.file}); got != c.want {
			t.Errorf("dialogOwnFile(%q) = %q, want %q", c.file, got, c.want)
		}
	}
	if got := dialogOwnFile(nil); got != "" {
		t.Errorf("no model: %q", got)
	}
	if defaultConfig().DialogFile {
		t.Error("the conversation settings from a file are off by default")
	}
}

func TestDialogBytes(t *testing.T) {
	text := "# comment\n[Кто ты]\nТебя зовут Тэя.\n"
	if got := string(dialogBytes(text, false)); got != text {
		t.Errorf("Linux, macOS, Android: %q", got)
	}
	if got := string(dialogBytes(text, true)); got != "\ufeff# comment\r\n[Кто ты]\r\nТебя зовут Тэя.\r\n" {
		t.Errorf("Windows: %q", got)
	}
	if got := dialogText("\ufeffa\r\nb\rc\n"); got != "a\nb\nc\n" {
		t.Errorf("dialogText: %q", got)
	}
}

func TestDialogAPI(t *testing.T) {
	a, call := dialogTestApp(t)
	code, st := call("GET", "/api/dialog", "")
	own, common := dialogPart(t, st, "own"), dialogPart(t, st, "common")
	if code != 200 || st["enabled"] != false || st["active"] != "" || own["exists"] != false || common["exists"] != false ||
		own["name"] != "gemma-4-E4B_q4_0-it.dialog.txt" || common["name"] != "dialog.txt" || st["model"] != "Gemma 4 E4B · Q4_0" {
		t.Fatalf("no files: %d %v", code, st)
	}
	// the file for all models
	text := "[Кто ты]\nТебя зовут Тэя.\n\n[Параметры]\ntemperature = 0.3\n"
	body, _ := json.Marshal(map[string]any{"scope": "common", "text": text})
	code, st = call("POST", "/api/dialog", string(body))
	if code != 200 || st["active"] != "common" || dialogPart(t, st, "common")["text"] != text {
		t.Fatalf("save common: %d %v", code, st)
	}
	if b, _ := os.ReadFile(filepath.Join(a.modelsDir, "dialog.txt")); string(b) != text {
		t.Errorf("dialog.txt on disk: %q", b)
	}
	if _, err := os.Stat(filepath.Join(a.modelsDir, "dialog.txt.tmp")); err == nil {
		t.Error("the temporary file is left")
	}
	// the model's own file wins
	body, _ = json.Marshal(map[string]any{"scope": "own", "text": "Own.\r\n"})
	code, st = call("POST", "/api/dialog", string(body))
	if code != 200 || st["active"] != "own" || dialogPart(t, st, "own")["text"] != "Own.\n" || dialogPart(t, st, "common")["text"] != text {
		t.Fatalf("save own: %d %v", code, st)
	}
	// the state: whether the files are there, without the texts
	sd := dialogPart(t, a.stateJSON(), "dialog")
	if sd["active"] != "own" || sd["enabled"] != false {
		t.Errorf("state: %v", sd)
	}
	if o, _ := sd["own"].(dialogFile); o.Text != "" || !o.Exists {
		t.Errorf("state own: %+v", sd["own"])
	}
	// remove the own file: back to dialog.txt; removing it again is no error
	for i := 0; i < 2; i++ {
		code, st = call("POST", "/api/dialog", `{"scope":"own","remove":true}`)
		if code != 200 || st["active"] != "common" || dialogPart(t, st, "own")["exists"] != false {
			t.Fatalf("remove own (%d): %d %v", i, code, st)
		}
	}
	// a file edited in Notepad: a byte order mark and \r\n
	_ = os.WriteFile(filepath.Join(a.modelsDir, "dialog.txt"), []byte("\ufeff[Кто ты]\r\nТэя.\r\n"), 0o644)
	if _, st = call("GET", "/api/dialog", ""); dialogPart(t, st, "common")["text"] != "[Кто ты]\nТэя.\n" {
		t.Errorf("Notepad file: %v", st)
	}
	// too big: not saved; a bigger file on disk is not read
	big, _ := json.Marshal(map[string]any{"scope": "common", "text": strings.Repeat("x", dialogMaxBytes+1)})
	if code, _ = call("POST", "/api/dialog", string(big)); code != 413 {
		t.Errorf("too big: %d", code)
	}
	_ = os.WriteFile(filepath.Join(a.modelsDir, "dialog.txt"), []byte(strings.Repeat("x", dialogMaxBytes+1)), 0o644)
	if _, st = call("GET", "/api/dialog", ""); dialogPart(t, st, "common")["error"] != "too_big" || dialogPart(t, st, "common")["text"] != nil {
		t.Errorf("too big on disk: %v", st)
	}
	// wrong requests
	for _, b := range []string{`{"scope":"x","text":"a"}`, `{"scope":"common"}`, `{"scope":"../x","text":"a"}`, `not json`} {
		if code, _ = call("POST", "/api/dialog", b); code != 400 {
			t.Errorf("%s: %d", b, code)
		}
	}
	if code, _ = call("PUT", "/api/dialog", "{}"); code != 405 {
		t.Errorf("PUT: %d", code)
	}
	// no model chosen: only the file for all models
	a.cfg.ActiveModel = "no-such-model"
	if code, _ = call("POST", "/api/dialog", `{"scope":"own","text":"a"}`); code != 400 {
		t.Errorf("own without a model: %d", code)
	}
	if _, st = call("GET", "/api/dialog", ""); st["own"] != nil {
		t.Errorf("own without a model: %v", st)
	}
}

func TestDialogSetting(t *testing.T) {
	a, call := dialogTestApp(t)
	a.cfg.UILanguage = "ru"    // /api/settings sets the language of the messages for the whole program
	defer setUILang(curLang()) // the other tests expect it as it was
	if code, st := call("POST", "/api/settings", `{"dialog_file": true}`); code != 200 || st["dialog_file"] != true || !a.cfg.DialogFile {
		t.Fatalf("turn on: %d %v", code, st)
	}
	if b, _ := os.ReadFile(filepath.Join(a.root, "config.json")); !strings.Contains(string(b), `"dialog_file": true`) {
		t.Errorf("config.json: %s", b)
	}
	if _, st := call("GET", "/api/dialog", ""); st["enabled"] != true {
		t.Errorf("GET /api/dialog: %v", st)
	}
	if sd := dialogPart(t, a.stateJSON(), "dialog"); sd["enabled"] != true {
		t.Errorf("state: %v", sd)
	}
	if code, st := call("POST", "/api/settings", `{"dialog_file": false}`); code != 200 || st["dialog_file"] != false || a.cfg.DialogFile {
		t.Errorf("turn off: %d %v", code, st)
	}
}
