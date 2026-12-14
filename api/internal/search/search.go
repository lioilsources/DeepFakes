// Package search finds candidate evidence pages for a claim. Providers
// return URLs only; the pipeline downloads and reads pages itself, so search
// results (SERPs) are never stored (Brave ToS, PRAVDOMER_SOURCES.md).
package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ErrBudget means the provider's daily query budget is used up.
var ErrBudget = errors.New("search budget exhausted")

// Query is one search request.
type Query struct {
	Text  string
	Lang  string // ISO 639-1, may be empty
	Limit int
}

// FactCheck is ClaimReview metadata from a fact-check database.
type FactCheck struct {
	Publisher string `json:"publisher"`
	Rating    string `json:"rating"`
	ClaimText string `json:"claim_text,omitempty"`
}

// Hit is one candidate page.
type Hit struct {
	URL       string
	Title     string
	Provider  string
	Published *time.Time
	FactCheck *FactCheck
}

// Provider is a search backend.
type Provider interface {
	Name() string
	Search(ctx context.Context, q Query) ([]Hit, error)
}

// Budget wraps a provider with a per-day query cap (UTC days).
type Budget struct {
	Provider
	PerDay int
	Now    func() time.Time
	// StateFile keeps the day's count across restarts; empty = memory only.
	// One process per file: there is no lock between processes.
	StateFile string

	mu   sync.Mutex
	day  string
	used int
}

type budgetState struct {
	Day  string `json:"day"`
	Used int    `json:"used"`
}

// Load restores the count from StateFile. A missing file means no usage yet;
// an unreadable one is an error, so a broken file cannot reset the cap.
func (b *Budget) Load() error {
	if b.StateFile == "" {
		return nil
	}
	raw, err := os.ReadFile(b.StateFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read search budget: %w", err)
	}
	var s budgetState
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("parse search budget %s: %w", b.StateFile, err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.day, b.used = s.Day, s.Used
	return nil
}

// Used returns today's query count.
func (b *Budget) Used() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.day != b.Now().UTC().Format(time.DateOnly) {
		return 0
	}
	return b.used
}

// take reserves one query and persists the count before it is spent.
func (b *Budget) take() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if d := b.Now().UTC().Format(time.DateOnly); d != b.day {
		b.day, b.used = d, 0
	}
	if b.used >= b.PerDay {
		return ErrBudget
	}
	b.used++
	if err := b.save(); err != nil {
		b.used--
		return fmt.Errorf("save search budget: %w", err)
	}
	return nil
}

func (b *Budget) save() error {
	if b.StateFile == "" {
		return nil
	}
	raw, err := json.Marshal(budgetState{Day: b.day, Used: b.used})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(b.StateFile), 0o755); err != nil {
		return err
	}
	tmp := b.StateFile + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, b.StateFile)
}

// Search counts the query against the budget before delegating.
func (b *Budget) Search(ctx context.Context, q Query) ([]Hit, error) {
	if b.PerDay > 0 {
		if err := b.take(); err != nil {
			return nil, fmt.Errorf("%s: %w", b.Name(), err)
		}
	}
	return b.Provider.Search(ctx, q)
}

func getJSON(ctx context.Context, hc *http.Client, u string, hdr map[string]string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("get: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(body))
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	return nil
}

func parseTime(s string) *time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", time.DateOnly} {
		if t, err := time.Parse(layout, s); err == nil {
			return &t
		}
	}
	return nil
}
