// Package spark asks spark-broker for the LLM before an analysis. SPARK is
// shared; the broker decides what runs. The lease closes on its own after
// IdleMin minutes without a heartbeat, so the API never has to release it.
package spark

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/lioilsources/DeepFakes/api/internal/llm"
)

// Lease keeps one until-idle broker lease for the LLM services.
type Lease struct {
	URL      string // broker base URL, e.g. http://spark:8100
	Token    string // optional bearer token
	Project  string
	Title    string
	Services []string
	Priority int
	IdleMin  int
	Poll     time.Duration // how often to ask while queued
	HTTP     *http.Client
	Now      func() time.Time
	Log      *slog.Logger

	once   sync.Once
	sem    chan struct{} // one caller talks to the broker at a time
	id     string
	lastHB time.Time
}

// heartbeatEvery limits heartbeats; the idle window is minutes long.
const heartbeatEvery = time.Minute

type job struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

var errGone = errors.New("lease gone")

// Ensure returns once the LLM lease is running. While the lease waits in the
// queue (a profile switch takes minutes) it blocks until ctx ends; that is
// reported as llm.ErrUnavailable. A broker that cannot be reached is logged
// and ignored: the gateway may still serve the model.
func (l *Lease) Ensure(ctx context.Context) error {
	l.once.Do(func() { l.sem = make(chan struct{}, 1) })
	select {
	case l.sem <- struct{}{}:
	case <-ctx.Done():
		return fmt.Errorf("%w: waiting for the model: %w", llm.ErrUnavailable, ctx.Err())
	}
	defer func() { <-l.sem }()

	err := l.ensure(ctx)
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return fmt.Errorf("%w: waiting for the model: %w", llm.ErrUnavailable, ctx.Err())
	default:
		l.Log.Warn("spark broker", "err", err)
		return nil
	}
}

func (l *Lease) ensure(ctx context.Context) error {
	if l.id != "" {
		j, err := l.get(ctx, l.id)
		if errors.Is(err, errGone) {
			l.id = ""
		} else if err != nil {
			return err
		} else if final(j.State) {
			l.id = ""
		} else if j.State == "running" {
			return l.heartbeat(ctx)
		}
	}
	if l.id == "" {
		j, err := l.submit(ctx)
		if err != nil {
			return err
		}
		l.id = j.ID
		l.lastHB = time.Time{}
		l.Log.Info("spark lease requested", "id", j.ID, "priority", l.Priority)
		if j.State == "running" {
			return l.heartbeat(ctx)
		}
	}
	t := time.NewTicker(l.Poll)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
		j, err := l.get(ctx, l.id)
		if err != nil {
			if errors.Is(err, errGone) {
				l.id = ""
			}
			return err
		}
		switch {
		case j.State == "running":
			l.Log.Info("spark lease running", "id", l.id)
			return l.heartbeat(ctx)
		case final(j.State):
			l.id = ""
			return fmt.Errorf("lease ended while queued (%s)", j.State)
		}
	}
}

func final(state string) bool {
	return state == "done" || state == "failed" || state == "cancelled"
}

func (l *Lease) submit(ctx context.Context) (job, error) {
	body := map[string]any{
		"project": l.Project, "session": "pravdomer-api", "title": l.Title,
		"priority": l.Priority, "until_idle": true, "idle_close_min": l.IdleMin, "heartbeat": true,
		"stages": []map[string]any{{"name": "llm", "services": l.Services, "mode": "lease"}},
	}
	var j job
	return j, l.do(ctx, http.MethodPost, "/v1/jobs", body, &j)
}

func (l *Lease) get(ctx context.Context, id string) (job, error) {
	var j job
	return j, l.do(ctx, http.MethodGet, "/v1/jobs/"+id, nil, &j)
}

func (l *Lease) heartbeat(ctx context.Context) error {
	now := l.Now()
	if !l.lastHB.IsZero() && now.Sub(l.lastHB) < heartbeatEvery {
		return nil
	}
	if err := l.do(ctx, http.MethodPost, "/v1/jobs/"+l.id+"/heartbeat", map[string]any{}, nil); err != nil {
		return err
	}
	l.lastHB = now
	return nil
}

func (l *Lease) do(ctx context.Context, method, path string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(l.URL, "/")+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if l.Token != "" {
		req.Header.Set("Authorization", "Bearer "+l.Token)
	}
	resp, err := l.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("broker %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return errGone
	}
	if resp.StatusCode/100 != 2 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("broker %s %s: HTTP %d: %s", method, path, resp.StatusCode, msg)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
