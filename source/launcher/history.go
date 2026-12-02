package main

// The history of translations (1.5; the author's decisions of 02.12.2026). Off by default («Не вести историю»); on —
// in «Настройки» or the welcome window. Every finished translation of the main window and every translated document
// is a JSON file in data/history; the last historyMax are kept, older ones are deleted at once. «Удалить» deletes one,
// «Стереть всё» all of them (a user who translated a confidential document). Nothing leaves the computer.
//   GET    /api/history?q=…   the entries, newest first, without their texts (a preview); q — a search in all texts
//   GET    /api/history/{id}  one entry with everything in it
//   POST   /api/history       write an entry (with "id" — replace that one: a document translated further); the
//                             history must be on (else 409); answers {id, time}
//   DELETE /api/history/{id}  delete one; DELETE /api/history — delete all

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	historyMax      = 300
	maxHistoryEntry = 16 << 20 // one entry: a long document with its translation
	historyPreview  = 160      // characters of the text and of the result in the list
)

type historyVariant struct {
	Styles []string `json:"styles"` // the styles that gave this text (the page shows their names)
	Text   string   `json:"text"`
}

type historyPage struct {
	N         int      `json:"n"`
	Title     string   `json:"title,omitempty"` // a part of a recording: «Часть 2 (0:26–0:44)»
	From      string   `json:"from,omitempty"`  // where the text came from: ocr, asr, pdf, docx, odt, file, field
	Src       string   `json:"src"`
	Tgt       string   `json:"tgt"`
	TgtChunks []string `json:"tgt_chunks,omitempty"` // the translations of the parts (the table «с оригиналом»)
	TgtLang   string   `json:"tgt_lang,omitempty"`
}

type historyEntry struct {
	ID       string           `json:"id"`
	Time     string           `json:"time"`           // RFC 3339, set by the launcher
	Kind     string           `json:"kind"`           // "text" (the main window) or "doc"
	Name     string           `json:"name,omitempty"` // a document: the name of its file
	DocKind  string           `json:"doc_kind,omitempty"`
	SrcLang  string           `json:"src_lang"`
	TgtLang  string           `json:"tgt_lang"`
	Text     string           `json:"text,omitempty"` // the main window: the text, its context, editing or not
	Ctx      string           `json:"ctx,omitempty"`
	Edit     bool             `json:"edit,omitempty"`
	Variants []historyVariant `json:"variants,omitempty"`
	Pages    []historyPage    `json:"pages,omitempty"`
}

// historyItem: an entry in the list (GET /api/history).
type historyItem struct {
	ID      string `json:"id"`
	Time    string `json:"time"`
	Kind    string `json:"kind"`
	Name    string `json:"name,omitempty"`
	SrcLang string `json:"src_lang"`
	TgtLang string `json:"tgt_lang"`
	Edit    bool   `json:"edit,omitempty"`
	Text    string `json:"text"`   // the start of the text (of the first page of a document)
	Result  string `json:"result"` // the start of the first variant (of the first translated page)
	Pages   int    `json:"pages,omitempty"`
	Chars   int    `json:"chars"` // the length of the whole text
}

var historyID = regexp.MustCompile(`^\d{8}-\d{6}-\d{3}-[0-9a-f]{6}$`)

func (a *App) historyDir() string { return filepath.Join(a.dataDir, "history") }

// historyCount: how many entries there are (for the button in the header; it shows when there are some).
func (a *App) historyCount() int {
	n := 0
	es, _ := os.ReadDir(a.historyDir())
	for _, e := range es {
		if historyID.MatchString(strings.TrimSuffix(e.Name(), ".json")) && strings.HasSuffix(e.Name(), ".json") {
			n++
		}
	}
	return n
}

// historyIDs: the ids of the entries, newest first (an id begins with its time).
func (a *App) historyIDs() []string {
	var ids []string
	es, _ := os.ReadDir(a.historyDir())
	for _, e := range es {
		id := strings.TrimSuffix(e.Name(), ".json")
		if strings.HasSuffix(e.Name(), ".json") && historyID.MatchString(id) {
			ids = append(ids, id)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(ids)))
	return ids
}

func (a *App) readHistory(id string) (*historyEntry, error) {
	if !historyID.MatchString(id) {
		return nil, os.ErrNotExist
	}
	b, err := os.ReadFile(filepath.Join(a.historyDir(), id+".json"))
	if err != nil {
		return nil, err
	}
	var e historyEntry
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, err
	}
	e.ID = id
	return &e, nil
}

func newHistoryID(now time.Time) string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return now.Format("20060102-150405-") + now.Format(".000")[1:] + "-" + hex.EncodeToString(b)
}

// writeHistory writes an entry (a new one, or replaces the one with the same id) and keeps only the last historyMax.
func (a *App) writeHistory(e *historyEntry, now time.Time) error {
	if e.Kind != "text" && e.Kind != "doc" {
		return errors.New("kind: text or doc")
	}
	if e.ID != "" && !historyID.MatchString(e.ID) {
		return errors.New("bad id")
	}
	if e.ID == "" || !fileExists(filepath.Join(a.historyDir(), e.ID+".json")) {
		e.ID = newHistoryID(now)
	}
	e.Time = now.Format(time.RFC3339)
	if err := os.MkdirAll(a.historyDir(), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(e, "", " ")
	if err != nil {
		return err
	}
	p := filepath.Join(a.historyDir(), e.ID+".json")
	if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(p+".tmp", p); err != nil {
		return err
	}
	ids := a.historyIDs()
	for i := historyMax; i < len(ids); i++ {
		_ = os.Remove(filepath.Join(a.historyDir(), ids[i]+".json"))
	}
	return nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// historyClip: the start of a text for the list — on one line, at most n characters.
func historyClip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n])) + "…"
}

func (e *historyEntry) item() historyItem {
	it := historyItem{ID: e.ID, Time: e.Time, Kind: e.Kind, Name: e.Name, SrcLang: e.SrcLang, TgtLang: e.TgtLang, Edit: e.Edit,
		Text: historyClip(e.Text, historyPreview), Chars: utf8.RuneCountInString(e.Text)}
	if len(e.Variants) > 0 {
		it.Result = historyClip(e.Variants[0].Text, historyPreview)
	}
	if e.Kind == "doc" {
		it.Pages = len(e.Pages)
		for _, p := range e.Pages {
			it.Chars += utf8.RuneCountInString(p.Src)
			if it.Text == "" && strings.TrimSpace(p.Src) != "" {
				it.Text = historyClip(p.Src, historyPreview)
			}
			if it.Result == "" && strings.TrimSpace(p.Tgt) != "" {
				it.Result = historyClip(p.Tgt, historyPreview)
			}
		}
	}
	return it
}

// matches: the search finds words in the name, the text, the variants and the pages, regardless of case.
func (e *historyEntry) matches(q string) bool {
	if q == "" {
		return true
	}
	has := func(s string) bool { return strings.Contains(strings.ToLower(s), q) }
	if has(e.Name) || has(e.Text) {
		return true
	}
	for _, v := range e.Variants {
		if has(v.Text) {
			return true
		}
	}
	for _, p := range e.Pages {
		if has(p.Src) || has(p.Tgt) {
			return true
		}
	}
	return false
}

func (a *App) historyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/history", func(w http.ResponseWriter, r *http.Request) {
		a.historyMu.Lock()
		defer a.historyMu.Unlock()
		switch r.Method {
		case http.MethodGet:
			q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
			items := []historyItem{}
			ids := a.historyIDs()
			for _, id := range ids {
				e, err := a.readHistory(id)
				if err == nil && e.matches(q) {
					items = append(items, e.item())
				}
			}
			a.mu.Lock()
			on := a.cfg.History
			a.mu.Unlock()
			writeJSON(w, 200, map[string]any{"items": items, "total": len(ids), "on": on, "max": historyMax, "dir": a.historyDir()})
		case http.MethodPost:
			a.mu.Lock()
			on := a.cfg.History
			a.mu.Unlock()
			if !on {
				jsonError(w, 409, "the history is off")
				return
			}
			body, err := io.ReadAll(io.LimitReader(r.Body, maxHistoryEntry+1))
			if err != nil || len(body) > maxHistoryEntry {
				jsonError(w, 413, "the entry is too large")
				return
			}
			var e historyEntry
			if err := json.Unmarshal(body, &e); err != nil {
				jsonError(w, 400, "bad request")
				return
			}
			if err := a.writeHistory(&e, time.Now()); err != nil {
				jsonError(w, 400, err.Error())
				return
			}
			writeJSON(w, 200, map[string]any{"id": e.ID, "time": e.Time})
		case http.MethodDelete:
			n := 0
			for _, id := range a.historyIDs() {
				if os.Remove(filepath.Join(a.historyDir(), id+".json")) == nil {
					n++
				}
			}
			logger.Printf("history: %d entries erased", n)
			writeJSON(w, 200, map[string]any{"deleted": n})
		default:
			jsonError(w, 405, "method not allowed")
		}
	})
	mux.HandleFunc("/api/history/", func(w http.ResponseWriter, r *http.Request) {
		a.historyMu.Lock()
		defer a.historyMu.Unlock()
		id := strings.TrimPrefix(r.URL.Path, "/api/history/")
		switch r.Method {
		case http.MethodGet:
			e, err := a.readHistory(id)
			if err != nil {
				jsonError(w, 404, "not found")
				return
			}
			writeJSON(w, 200, e)
		case http.MethodDelete:
			if !historyID.MatchString(id) || os.Remove(filepath.Join(a.historyDir(), id+".json")) != nil {
				jsonError(w, 404, "not found")
				return
			}
			writeJSON(w, 200, map[string]any{"deleted": 1})
		default:
			jsonError(w, 405, "method not allowed")
		}
	})
}
