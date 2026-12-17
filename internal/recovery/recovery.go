// Package recovery keeps long-running background loops alive after a panic.
package recovery

import (
	"log"
	"runtime/debug"
	"sync"
	"time"
)

// Guard runs one unit of background work and recovers a panic from it. The
// zero value is ready to use. A recovered panic is logged with its stack at
// most once per Interval, so a panic that repeats on every tick cannot flood
// the container log.
type Guard struct {
	Name     string
	Interval time.Duration                 // default one minute
	Logf     func(format string, v ...any) // default log.Printf

	mu         sync.Mutex
	last       time.Time
	suppressed int
}

// Do runs fn and reports whether it panicked.
func (g *Guard) Do(fn func()) (panicked bool) {
	defer func() {
		if value := recover(); value != nil {
			panicked = true
			g.report(value, debug.Stack())
		}
	}()
	fn()
	return false
}

func (g *Guard) report(value any, stack []byte) {
	interval := g.Interval
	if interval <= 0 {
		interval = time.Minute
	}
	now := time.Now()
	g.mu.Lock()
	if !g.last.IsZero() && now.Sub(g.last) < interval {
		g.suppressed++
		g.mu.Unlock()
		return
	}
	suppressed := g.suppressed
	g.last, g.suppressed = now, 0
	g.mu.Unlock()

	name, logf := g.Name, g.Logf
	if name == "" {
		name = "background task"
	}
	if logf == nil {
		logf = log.Printf
	}
	logf("%s recovered from panic (%d more since the last report): %v\n%s", name, suppressed, value, stack)
}
