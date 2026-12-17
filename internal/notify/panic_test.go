package notify

import (
	"bytes"
	"context"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/slymanmrcan/sentinel/internal/monitor"
)

type panicOnceSource struct {
	fakeSource
	calls atomic.Int32
}

func (s *panicOnceSource) SystemServices(context.Context) monitor.SystemdSnapshot {
	if s.calls.Add(1) == 1 {
		panic("services snapshot failure")
	}
	return monitor.SystemdSnapshot{}
}

type panicOnceRepo struct {
	memoryRepo
	saves atomic.Int32
}

func (r *panicOnceRepo) SetSetting(ctx context.Context, key, value string) error {
	if r.saves.Add(1) == 1 {
		panic("state save failure")
	}
	return r.memoryRepo.SetSetting(ctx, key, value)
}

type lockedLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// A panic at startup and another inside the event loop must not stop delivery.
func TestRunKeepsDeliveringAfterPanics(t *testing.T) {
	logs := &lockedLog{}
	log.SetOutput(logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	e := New(testConfig(), &panicOnceRepo{}, &panicOnceSource{})
	e.panics.Interval = time.Nanosecond // report each panic, not one per minute
	delivered := make(chan string, 8)
	e.sender.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		delivered <- string(body)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Header: make(http.Header)}, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	escaped := make(chan any, 1)
	go func() {
		defer func() { escaped <- recover() }()
		e.Run(ctx)
	}()
	if !e.Test() {
		t.Fatal("test request was not accepted")
	}
	timeout := time.After(10 * time.Second)
	for found := false; !found; {
		select {
		case body := <-delivered:
			found = strings.Contains(body, "Telegram test bildirimi")
		case <-timeout:
			t.Fatal("no delivery after recovered panics")
		}
	}
	cancel()
	select {
	case value := <-escaped:
		if value != nil {
			t.Fatalf("panic escaped Run: %v", value)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
	for _, want := range []string{"services snapshot failure", "state save failure"} {
		if !strings.Contains(logs.String(), want) {
			t.Fatalf("recovered panic %q was not logged", want)
		}
	}
}

func TestDeliverTurnsSenderPanicIntoRetryableFailure(t *testing.T) {
	e := testEngine()
	e.sender.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		panic("transport failure with 123:secret")
	})
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	r := e.deliver(context.Background(), message{ID: "7", Text: "x"})
	if r.ID != "7" || r.OK || r.Permanent || r.Error == "" || strings.Contains(r.Error, "secret") {
		t.Fatalf("unexpected delivery result: %+v", r)
	}
	if !strings.Contains(logs.String(), "transport failure") || strings.Contains(logs.String(), "123:secret") {
		t.Fatalf("panic log missing or exposes the bot token: %q", logs.String())
	}
}
