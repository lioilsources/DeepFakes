package spark

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/lioilsources/DeepFakes/api/internal/llm"
)

// fakeBroker answers like spark-broker: a job is queued for `queuedPolls`
// GETs, then running; done jobs disappear into "done".
type fakeBroker struct {
	mu          sync.Mutex
	queuedPolls int
	submits     []map[string]any
	heartbeats  int
	state       string
	polls       int
}

func (b *fakeBroker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/jobs":
		var m map[string]any
		json.NewDecoder(r.Body).Decode(&m)
		b.submits = append(b.submits, m)
		b.state, b.polls = "queued", 0
		if b.queuedPolls == 0 {
			b.state = "running"
		}
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(job{ID: "j1", State: b.state})
	case r.Method == http.MethodGet && r.URL.Path == "/v1/jobs/j1":
		if b.state == "queued" {
			b.polls++
			if b.polls >= b.queuedPolls {
				b.state = "running"
			}
		}
		json.NewEncoder(w).Encode(job{ID: "j1", State: b.state})
	case r.Method == http.MethodPost && r.URL.Path == "/v1/jobs/j1/heartbeat":
		b.heartbeats++
		io.WriteString(w, `{}`)
	default:
		http.NotFound(w, r)
	}
}

func newLease(t *testing.T, h http.Handler, now *time.Time) *Lease {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Lease{URL: srv.URL, Project: "deepfake", Title: "t", Services: []string{"qwen36"},
		Priority: 99, IdleMin: 15, Poll: time.Millisecond, HTTP: srv.Client(),
		Now: func() time.Time { return *now }, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func TestEnsureWaitsUntilRunningThenReuses(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	b := &fakeBroker{queuedPolls: 3}
	l := newLease(t, b, &now)
	if err := l.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(b.submits) != 1 || b.state != "running" || b.heartbeats != 1 {
		t.Fatalf("submits %d state %s heartbeats %d", len(b.submits), b.state, b.heartbeats)
	}
	s := b.submits[0]
	if s["project"] != "deepfake" || s["priority"].(float64) != 99 || s["until_idle"] != true || s["idle_close_min"].(float64) != 15 {
		t.Fatalf("submit %v", s)
	}
	// Within a minute: no new lease, no extra heartbeat.
	now = now.Add(30 * time.Second)
	l.Ensure(context.Background())
	if len(b.submits) != 1 || b.heartbeats != 1 {
		t.Fatalf("reuse: submits %d heartbeats %d", len(b.submits), b.heartbeats)
	}
	now = now.Add(2 * time.Minute)
	l.Ensure(context.Background())
	if b.heartbeats != 2 {
		t.Fatalf("heartbeat after a minute: %d", b.heartbeats)
	}
}

func TestEnsureRequestsAgainAfterIdleClose(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	b := &fakeBroker{}
	l := newLease(t, b, &now)
	l.Ensure(context.Background())
	b.mu.Lock()
	b.state = "done" // closed after the idle window
	b.mu.Unlock()
	if err := l.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(b.submits) != 2 {
		t.Fatalf("submits %d", len(b.submits))
	}
}

func TestEnsureTimeoutIsLLMUnavailable(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	l := newLease(t, &fakeBroker{queuedPolls: 1 << 30}, &now)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := l.Ensure(ctx); !errors.Is(err, llm.ErrUnavailable) {
		t.Fatalf("err %v", err)
	}
}

func TestBrokerDownDoesNotBlock(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	l := newLease(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}), &now)
	if err := l.Ensure(context.Background()); err != nil {
		t.Fatalf("broker error should not fail the analysis: %v", err)
	}
}
