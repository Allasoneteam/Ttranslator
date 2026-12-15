package main

// The settings of the conversation with the model (1.6, the author's request of 14.12.2026): a text file next to the
// model gives the instruction and the parameters of «Спросить модель» instead of the automatic ones —
// models/<the model's file without .gguf>.dialog.txt for that model, models/dialog.txt for every model without a file
// of its own. Settings turn it on (config "dialog_file", off by default; then there is no file either), the window
// edits the files in its own editor (on Android it is the only way to reach them) and reads the file in use before
// every question (index.html: DIALOG, dialogParse). The launcher only finds, reads, writes and removes the files;
// translations, documents and the tests do not use them.

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	dialogCommonFile = "dialog.txt"
	dialogSuffix     = ".dialog.txt"
	dialogMaxBytes   = 64 * 1024 // a longer instruction would fill the model's memory anyway (ctx 4096 tokens)
)

// dialogOwnFile is the name of the model's own file: its file without the extension and ".dialog.txt"
// (gemma-4-E4B_q4_0-it.gguf → gemma-4-E4B_q4_0-it.dialog.txt); "" without a model.
func dialogOwnFile(m *ModelSpec) string {
	if m == nil || m.File == "" {
		return ""
	}
	return strings.TrimSuffix(m.File, filepath.Ext(m.File)) + dialogSuffix
}

type dialogFile struct {
	Name   string `json:"name"`
	Exists bool   `json:"exists"`
	Text   string `json:"text,omitempty"`
	Error  string `json:"error,omitempty"` // "too_big": larger than dialogMaxBytes (the window says it in its language); else the error
}

// readDialog reads a file: the text without a byte order mark and with \n at the ends of lines.
func readDialog(dir, name string) dialogFile {
	f := dialogFile{Name: name}
	if name == "" {
		return f
	}
	p := filepath.Join(dir, name)
	st, err := os.Stat(p)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			f.Exists, f.Error = true, err.Error()
		}
		return f
	}
	f.Exists = true
	if st.IsDir() {
		f.Error = "not a file"
		return f
	}
	if st.Size() > dialogMaxBytes {
		f.Error = "too_big"
		return f
	}
	b, err := os.ReadFile(p)
	if err != nil {
		f.Error = err.Error()
		return f
	}
	f.Text = dialogText(string(b))
	return f
}

// dialogText: without a byte order mark, \r\n and \r → \n.
func dialogText(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// dialogBytes is the file for the text: on Windows the lines end with \r\n and the file starts with a byte order mark
// (so every Notepad shows it right), elsewhere it is plain UTF-8 with \n.
func dialogBytes(text string, windows bool) []byte {
	text = dialogText(text)
	if windows {
		text = "\ufeff" + strings.ReplaceAll(text, "\n", "\r\n")
	}
	return []byte(text)
}

// writeDialog writes the file through a temporary one.
func writeDialog(dir, name, text string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	p := filepath.Join(dir, name)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, dialogBytes(text, runtime.GOOS == "windows"), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// dialogInfo is what the window needs to show and use the setting: on or off, the files and which one is in use
// ("own", "common" or ""); with texts for /api/dialog, without them for /api/state. Call it without a.mu.
func (a *App) dialogInfo(texts bool) map[string]any {
	a.mu.Lock()
	m := a.findModel(a.cfg.ActiveModel)
	on, dir := a.cfg.DialogFile, a.modelsDir
	a.mu.Unlock()
	return dialogInfoFor(dir, m, on, texts)
}

func dialogInfoFor(dir string, m *ModelSpec, on, texts bool) map[string]any {
	own, common := readDialogMaybe(dir, dialogOwnFile(m), texts), readDialogMaybe(dir, dialogCommonFile, texts)
	active := ""
	switch {
	case own.Exists:
		active = "own"
	case common.Exists:
		active = "common"
	}
	out := map[string]any{"enabled": on, "active": active, "common": common}
	if own.Name != "" {
		out["own"] = own
		out["model"] = m.Name
	}
	return out
}

// readDialogMaybe: the file with its text, or only whether it is there (for the state, which the window asks for
// every few seconds).
func readDialogMaybe(dir, name string, text bool) dialogFile {
	if text || name == "" {
		return readDialog(dir, name)
	}
	f := dialogFile{Name: name}
	if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
		f.Exists = true
	}
	return f
}

// /api/dialog: GET — the setting and both files with their texts; POST {scope: "own"|"common", text} — save the file,
// {scope, remove: true} — remove it (the model's own file: the model goes back to dialog.txt). The answer is the same
// as for GET.
func (a *App) dialogRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/dialog", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, a.dialogInfo(true))
		case http.MethodPost:
			var req struct {
				Scope  string  `json:"scope"`
				Text   *string `json:"text"`
				Remove bool    `json:"remove"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 8*dialogMaxBytes)).Decode(&req); err != nil {
				jsonError(w, 400, tr("неверный запрос"))
				return
			}
			a.mu.Lock()
			m := a.findModel(a.cfg.ActiveModel)
			dir := a.modelsDir
			a.mu.Unlock()
			name := ""
			switch req.Scope {
			case "common":
				name = dialogCommonFile
			case "own":
				if name = dialogOwnFile(m); name == "" {
					jsonError(w, 400, tr("неизвестная модель"))
					return
				}
			default:
				jsonError(w, 400, tr("неверный запрос"))
				return
			}
			switch {
			case req.Remove:
				if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
					jsonError(w, 500, tr("не удалось удалить файл: ")+err.Error())
					return
				}
				logger.Printf("dialog settings removed: %s", name)
			case req.Text == nil:
				jsonError(w, 400, tr("неверный запрос"))
				return
			case len(*req.Text) > dialogMaxBytes:
				jsonError(w, 413, tr("файл настроек разговора больше 64 КБ"))
				return
			default:
				if err := writeDialog(dir, name, *req.Text); err != nil {
					jsonError(w, 500, tr("не удалось записать файл: ")+err.Error())
					return
				}
				logger.Printf("dialog settings saved: %s (%d bytes)", name, len(*req.Text))
			}
			writeJSON(w, 200, a.dialogInfo(true))
		default:
			jsonError(w, 405, "method not allowed")
		}
	})
}
