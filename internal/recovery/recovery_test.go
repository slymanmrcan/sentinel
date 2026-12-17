package recovery

import (
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDoRecoversAndReportsPanics(t *testing.T) {
	var logs []string
	guard := Guard{Name: "collector", Logf: func(format string, v ...any) { logs = append(logs, fmt.Sprintf(format, v...)) }}
	ran := false
	if guard.Do(func() { ran = true }) || !ran {
		t.Fatal("normal work reported as a panic or not run")
	}
	if !guard.Do(func() { panic("boom") }) {
		t.Fatal("panic was not reported")
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "collector recovered from panic") ||
		!strings.Contains(logs[0], "boom") || !strings.Contains(logs[0], "goroutine") {
		t.Fatalf("panic log lacks name, value or stack: %q", logs)
	}
}

func TestRepeatedPanicsAreLoggedOncePerInterval(t *testing.T) {
	var logs []string
	guard := Guard{Interval: 50 * time.Millisecond, Logf: func(format string, v ...any) { logs = append(logs, fmt.Sprintf(format, v...)) }}
	for i := 0; i < 5; i++ {
		guard.Do(func() { panic(i) })
	}
	if len(logs) != 1 {
		t.Fatalf("repeated panics flooded the log: %d entries", len(logs))
	}
	time.Sleep(60 * time.Millisecond)
	guard.Do(func() { panic("later") })
	if len(logs) != 2 || !strings.Contains(logs[1], "(4 more since the last report)") || !strings.Contains(logs[1], "later") {
		t.Fatalf("suppressed panics were not counted: %q", logs)
	}
}

func TestZeroGuardIsUsable(t *testing.T) {
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	var guard Guard
	if !guard.Do(func() { panic("zero value") }) {
		t.Fatal("zero guard did not recover")
	}
}
