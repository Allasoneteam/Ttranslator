package main

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// signalWriter: a recorder that says when the first bytes of the answer reach the page.
type signalWriter struct {
	*httptest.ResponseRecorder
	mu    sync.Mutex
	first chan struct{}
}

func (w *signalWriter) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.ResponseRecorder.Write(b)
	select {
	case w.first <- struct{}{}:
	default:
	}
	return n, err
}

func (w *signalWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ResponseRecorder.Flush()
}

// A request with a picture or speech that the page stopped before the engine answered anything restarts the engine —
// it would take the picture in up to a minute and more, and every request after it would wait (the author's report of
// 07.12.2026); a request without a picture, or one whose answer has begun, does not. A request that comes while the
// engine restarts waits for it.
func TestStuckEngine(t *testing.T) {
	logger = log.New(io.Discard, "", 0)
	var calls atomic.Int32
	old := engineStuck
	engineStuck = func(a *App, port int) { calls.Add(1) }
	defer func() { engineStuck = old }()
	eng := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body) // then the server notices when the launcher goes away
		switch r.URL.Query().Get("mode") {
		case "answer": // the first words at once, then the rest — never
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: {}\n\n"))
			w.(http.Flusher).Flush()
		case "quick":
			_, _ = w.Write([]byte("data: [DONE]\n\n"))
			return
		}
		select { // still taking the request in
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
		}
	}))
	defer eng.Close()
	u, _ := url.Parse(eng.URL)
	port, _ := strconv.Atoi(u.Port())
	a := &App{engPort: port, engKey: "k", engStatus: "ready"}
	run := func(body, mode string) {
		ctx, cancel := context.WithCancel(context.Background())
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions?mode="+mode, strings.NewReader(body)).WithContext(ctx)
		w := &signalWriter{ResponseRecorder: httptest.NewRecorder(), first: make(chan struct{}, 1)}
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer func() { _ = recover() }() // a server would hide the panic of a proxy whose page went away
			a.handleProxy(w, req)
		}()
		if mode == "answer" {
			select {
			case <-w.first:
			case <-time.After(5 * time.Second):
				t.Error("no answer")
			}
		} else {
			time.Sleep(200 * time.Millisecond)
		}
		cancel()
		<-done
	}
	picture := `{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/jpeg;base64,AAAA"}},{"type":"text","text":"Read"}]}]}`
	run(picture, "")
	if n := calls.Load(); n != 1 {
		t.Fatalf("a picture stopped before the answer: %d restarts, want 1", n)
	}
	run(`{"messages":[{"role":"user","content":"Hallo"}]}`, "")
	if n := calls.Load(); n != 1 {
		t.Errorf("a text stopped before the answer: %d restarts, want none", n)
	}
	run(`{"messages":[{"role":"user","content":[{"type":"input_audio","input_audio":{"data":"AAAA","format":"wav"}}]}]}`, "")
	if n := calls.Load(); n != 2 {
		t.Errorf("speech stopped before the answer: %d restarts, want 2", n)
	}
	run(picture, "answer")
	if n := calls.Load(); n != 2 {
		t.Errorf("a picture stopped after the answer began: %d restarts, want 2", n)
	}
	if a.engBusy.Load() != 0 {
		t.Error("busy after the requests")
	}

	// the engine restarts after a stopped picture: a request waits for it instead of «the model is still loading»
	a.mu.Lock()
	a.stuckAt, a.engStatus = time.Now(), "starting"
	a.mu.Unlock()
	go func() {
		time.Sleep(300 * time.Millisecond)
		a.mu.Lock()
		a.engStatus = "ready"
		a.mu.Unlock()
	}()
	t0 := time.Now()
	rec := httptest.NewRecorder()
	a.handleProxy(rec, httptest.NewRequest(http.MethodPost, "/v1/chat/completions?mode=quick", strings.NewReader(`{}`)))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "[DONE]") || time.Since(t0) < 250*time.Millisecond {
		t.Errorf("a request during the restart: %d %q after %v", rec.Code, rec.Body.String(), time.Since(t0))
	}
	// a minute later (or an engine that is loading for another reason) — no waiting: «the model is still loading»
	a.mu.Lock()
	a.stuckAt, a.engStatus = time.Now().Add(-2*time.Minute), "starting"
	a.mu.Unlock()
	rec = httptest.NewRecorder()
	a.handleProxy(rec, httptest.NewRequest(http.MethodPost, "/v1/chat/completions?mode=quick", strings.NewReader(`{}`)))
	if rec.Code != 503 {
		t.Errorf("a loading engine: %d, want 503", rec.Code)
	}
}

// restartStuckEngine leaves an engine alone that is not the one stopped, not ready, or busy with another request.
func TestStuckEngineGuards(t *testing.T) {
	logger = log.New(io.Discard, "", 0)
	for name, a := range map[string]*App{
		"another engine": {engPort: 2, engStatus: "ready"},
		"not ready":      {engPort: 1, engStatus: "starting"},
		"unloaded":       {engPort: 1, engStatus: "ready", unloaded: true},
		"no process":     {engPort: 1, engStatus: "ready"},
	} {
		a.restartStuckEngine(1)
		if !a.stuckAt.IsZero() || a.engStatus == "stopped" {
			t.Errorf("%s: restarted", name)
		}
	}
}
