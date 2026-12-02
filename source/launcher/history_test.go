package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func historyApp(t *testing.T, on bool) (*App, func(method, path, body string) (int, string)) {
	t.Helper()
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	a := &App{dataDir: t.TempDir()}
	a.cfg = defaultConfig()
	a.cfg.History = on
	mux := http.NewServeMux()
	a.historyRoutes(mux)
	call := func(method, path, body string) (int, string) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rec.Code, rec.Body.String()
	}
	return a, call
}

func TestHistoryOffByDefault(t *testing.T) {
	if defaultConfig().History || defaultConfig().NoTextLimit {
		t.Error("1.5: the history and the unlimited text are off by default")
	}
	a, call := historyApp(t, false)
	if code, body := call("POST", "/api/history", `{"kind":"text","text":"Hallo","src_lang":"de","tgt_lang":"ru"}`); code != 409 {
		t.Errorf("history off: POST %d %s", code, body)
	}
	if _, err := os.Stat(a.historyDir()); err == nil {
		t.Error("history off: no folder data/history")
	}
	if code, body := call("GET", "/api/history", ""); code != 200 || !strings.Contains(body, `"items":[]`) || !strings.Contains(body, `"on":false`) {
		t.Errorf("history off: GET %d %s", code, body)
	}
}

func TestHistoryWriteListSearchDelete(t *testing.T) {
	a, call := historyApp(t, true)
	code, body := call("POST", "/api/history", `{"kind":"text","text":"Guten   Morgen,\nliebe Freunde!","ctx":"ein Brief","src_lang":"de","tgt_lang":"ru",
		"variants":[{"styles":["neutral","concise"],"text":"Доброе утро, дорогие друзья!"},{"styles":["casual"],"text":"Привет, друзья!"}]}`)
	var r struct{ ID, Time string }
	if code != 200 || json.Unmarshal([]byte(body), &r) != nil || !historyID.MatchString(r.ID) || r.Time == "" {
		t.Fatalf("POST: %d %s", code, body)
	}
	time.Sleep(2 * time.Millisecond)
	code, body = call("POST", "/api/history", `{"kind":"doc","name":"Bericht.pdf","doc_kind":"pdf","src_lang":"de","tgt_lang":"en",
		"pages":[{"n":1,"from":"pdf","src":"Erste Seite.","tgt":"First page.","tgt_chunks":["First page."],"tgt_lang":"en"},{"n":2,"from":"ocr","src":"Zweite Seite.","tgt":""}]}`)
	var d struct{ ID string }
	if code != 200 || json.Unmarshal([]byte(body), &d) != nil {
		t.Fatalf("POST doc: %d %s", code, body)
	}
	// the list: newest first, previews on one line
	_, body = call("GET", "/api/history", "")
	var l struct {
		Items []historyItem `json:"items"`
		Total int           `json:"total"`
		On    bool          `json:"on"`
	}
	if json.Unmarshal([]byte(body), &l) != nil || l.Total != 2 || !l.On || len(l.Items) != 2 {
		t.Fatalf("GET: %s", body)
	}
	if it := l.Items[0]; it.ID != d.ID || it.Kind != "doc" || it.Pages != 2 || it.Text != "Erste Seite." || it.Result != "First page." || it.Name != "Bericht.pdf" {
		t.Errorf("the document first: %+v", it)
	}
	if it := l.Items[1]; it.Text != "Guten Morgen, liebe Freunde!" || it.Result != "Доброе утро, дорогие друзья!" || it.Chars != 30 {
		t.Errorf("the text: %+v", it)
	}
	// search: in the name, the text, the variants and the pages, any case
	for q, want := range map[string]int{"FREUNDE": 1, "привет": 1, "bericht": 1, "zweite": 1, "page": 1, "nothing": 0, "": 2} {
		_, body = call("GET", "/api/history?q="+q, "")
		if json.Unmarshal([]byte(body), &l) != nil || len(l.Items) != want {
			t.Errorf("search %q: %d items, want %d", q, len(l.Items), want)
		}
	}
	// one entry with everything
	code, body = call("GET", "/api/history/"+r.ID, "")
	var e historyEntry
	if code != 200 || json.Unmarshal([]byte(body), &e) != nil || e.Ctx != "ein Brief" || len(e.Variants) != 2 || e.Variants[0].Styles[1] != "concise" {
		t.Errorf("GET one: %d %s", code, body)
	}
	// a document translated further: the same entry is replaced (its id stays)
	code, body = call("POST", "/api/history", `{"id":"`+d.ID+`","kind":"doc","name":"Bericht.pdf","src_lang":"de","tgt_lang":"en",
		"pages":[{"n":1,"src":"Erste Seite.","tgt":"First page."},{"n":2,"src":"Zweite Seite.","tgt":"Second page."}]}`)
	if code != 200 || !strings.Contains(body, d.ID) || a.historyCount() != 2 {
		t.Errorf("replace: %d %s, %d entries", code, body, a.historyCount())
	}
	if e2, _ := a.readHistory(d.ID); e2 == nil || e2.Pages[1].Tgt != "Second page." {
		t.Errorf("replaced: %+v", e2)
	}
	// bad requests
	for _, bad := range []string{`{"kind":"chat"}`, `{"kind":"text","id":"../../config"}`, `not json`} {
		if code, body := call("POST", "/api/history", bad); code != 400 {
			t.Errorf("%s: %d %s", bad, code, body)
		}
	}
	if code, _ := call("GET", "/api/history/..%2fconfig", ""); code != 404 {
		t.Errorf("a bad id: %d", code)
	}
	// delete one, then all
	if code, _ := call("DELETE", "/api/history/"+r.ID, ""); code != 200 || a.historyCount() != 1 {
		t.Errorf("delete one: %d, %d left", code, a.historyCount())
	}
	if code, _ := call("DELETE", "/api/history/"+r.ID, ""); code != 404 {
		t.Errorf("delete again: %d", code)
	}
	_ = os.WriteFile(filepath.Join(a.historyDir(), "notes.txt"), []byte("not an entry"), 0o644)
	if code, body := call("DELETE", "/api/history", ""); code != 200 || !strings.Contains(body, `"deleted":1`) || a.historyCount() != 0 {
		t.Errorf("erase all: %d %s", code, body)
	}
	if _, err := os.Stat(filepath.Join(a.historyDir(), "notes.txt")); err != nil {
		t.Error("«Стереть всё» deletes only the entries")
	}
}

func TestHistoryKeepsTheLast(t *testing.T) {
	a, _ := historyApp(t, true)
	t0 := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	for i := 0; i < historyMax+5; i++ {
		e := &historyEntry{Kind: "text", Text: "t", SrcLang: "en", TgtLang: "ru"}
		if err := a.writeHistory(e, t0.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	ids := a.historyIDs()
	if len(ids) != historyMax || !strings.HasPrefix(ids[0], "20261202-100504-") || !strings.HasPrefix(ids[len(ids)-1], "20261202-100005-") {
		t.Errorf("kept %d entries: %s … %s", len(ids), ids[0], ids[len(ids)-1])
	}
}
