package monitor

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/slymanmrcan/sentinel/internal/config"
	"github.com/slymanmrcan/sentinel/internal/store"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func captureLog(t *testing.T) *lockedBuffer {
	t.Helper()
	buffer := &lockedBuffer{}
	log.SetOutput(buffer)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return buffer
}

func waitUntil(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("condition not reached after a recovered panic")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type panicOnceContainers struct{ calls atomic.Int32 }

func (s *panicOnceContainers) Collect(context.Context) ([]ContainerMetric, error) {
	if s.calls.Add(1) == 1 {
		panic("container source failure")
	}
	return []ContainerMetric{{ID: "abc123", Name: "web", State: "running", StatsAvailable: true}}, nil
}

func TestContainerLoopContinuesAfterPanic(t *testing.T) {
	logs := captureLog(t)
	c := New(nil, config.Config{})
	c.containerSrc = &panicOnceContainers{}
	c.setContainerInterval(10 * time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); c.runContainers(ctx) }()
	defer func() { cancel(); <-done }()

	waitUntil(t, func() bool {
		snapshot := c.Containers()
		return snapshot.Available && len(snapshot.Containers) == 1
	})
	if !strings.Contains(logs.String(), "container source failure") {
		t.Fatalf("recovered panic was not logged: %q", logs.String())
	}
}

func TestCollectionLoopContinuesAfterPanic(t *testing.T) {
	logs := captureLog(t)
	db, err := store.Open(filepath.Join(t.TempDir(), "panic.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestDB(t, db)
	c := New(db, config.Config{})
	c.sampleInterval = 20 * time.Millisecond
	var calls atomic.Int32
	c.AlertObserver = func(store.Metric, []store.AlertRule) {
		if calls.Add(1) == 1 {
			panic("alert observer failure")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); c.Start(ctx) }()
	defer func() { cancel(); <-done }()

	// The first sample panics before it is stored; a later one must become current.
	waitUntil(t, func() bool {
		return calls.Load() >= 2 && !hasUnavailable(c.Current().Unavailable, "stale")
	})
	if !strings.Contains(logs.String(), "alert observer failure") {
		t.Fatalf("recovered panic was not logged: %q", logs.String())
	}
}
