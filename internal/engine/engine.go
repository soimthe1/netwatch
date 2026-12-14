// Package engine runs discovery, polling, alerting and notifications.
package engine

import (
	"context"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/soimthe1/netwatch/internal/snmp"
	"github.com/soimthe1/netwatch/internal/store"
)

const (
	keyConfig      = "config"
	keyCredentials = "credentials"
	keyLastScan    = "last_scan"
)

type counter struct {
	in, out uint64
	ts      time.Time
}

// Engine owns all background work.
type Engine struct {
	st *store.Store

	mu       sync.Mutex
	scan     ScanState
	polling  bool
	lastPoll int64
	counters map[int64]map[int]counter // device -> ifIndex -> last octets
	wake     chan struct{}
}

func New(st *store.Store) *Engine {
	return &Engine{st: st, counters: map[int64]map[int]counter{}, wake: make(chan struct{}, 1)}
}

func (e *Engine) Store() *store.Store { return e.st }

// Config returns the saved settings with defaults filled in.
func (e *Engine) Config() Config {
	c := DefaultConfig()
	if _, err := e.st.Get(keyConfig, &c); err != nil {
		log.Printf("config: %v", err)
	}
	_ = c.Normalize()
	return c
}

func (e *Engine) SaveConfig(c Config) error {
	if err := c.Normalize(); err != nil {
		return err
	}
	if err := e.st.Set(keyConfig, c); err != nil {
		return err
	}
	e.Wake()
	return nil
}

func (e *Engine) Credentials() []snmp.Credential {
	var list []snmp.Credential
	if _, err := e.st.Get(keyCredentials, &list); err != nil {
		log.Printf("credentials: %v", err)
	}
	return list
}

func (e *Engine) SaveCredentials(list []snmp.Credential) error {
	return e.st.Set(keyCredentials, list)
}

func credByID(list []snmp.Credential, id int64) (snmp.Credential, bool) {
	i := slices.IndexFunc(list, func(c snmp.Credential) bool { return c.ID == id })
	if i < 0 {
		return snmp.Credential{}, false
	}
	return list[i], true
}

// Wake makes the scheduler re-read settings now.
func (e *Engine) Wake() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

// Status is shown in the UI header.
type Status struct {
	Scan     ScanState `json:"scan"`
	Polling  bool      `json:"polling"`
	LastPoll int64     `json:"lastPoll"`
}

func (e *Engine) Status() Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	return Status{Scan: e.scan, Polling: e.polling, LastPoll: e.lastPoll}
}

// Run schedules polling, discovery and pruning until ctx ends.
func (e *Engine) Run(ctx context.Context) {
	go e.pollLoop(ctx)
	go e.scanLoop(ctx)
	go func() {
		for {
			cfg := e.Config()
			if err := e.st.Prune(time.Now().AddDate(0, 0, -cfg.RetentionDays).Unix()); err != nil {
				log.Printf("prune: %v", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(24 * time.Hour):
			}
		}
	}()
}

func (e *Engine) pollLoop(ctx context.Context) {
	for {
		e.PollAll()
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Duration(e.Config().PollIntervalSec) * time.Second):
		}
	}
}

func (e *Engine) scanLoop(ctx context.Context) {
	for {
		cfg := e.Config()
		var last int64
		_, _ = e.st.Get(keyLastScan, &last)
		if cfg.ScanIntervalMin > 0 && len(cfg.Ranges) > 0 &&
			time.Since(time.Unix(last, 0)) >= time.Duration(cfg.ScanIntervalMin)*time.Minute {
			if err := e.StartScan(); err != nil {
				log.Printf("scheduled scan: %v", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-e.wake:
		case <-time.After(time.Minute):
		}
	}
}

// workers runs fn over items with n goroutines.
func workers[T any](items []T, n int, fn func(T)) {
	ch := make(chan T)
	var wg sync.WaitGroup
	for range min(n, max(len(items), 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range ch {
				fn(it)
			}
		}()
	}
	for _, it := range items {
		ch <- it
	}
	close(ch)
	wg.Wait()
}
