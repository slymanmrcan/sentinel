package monitor

import (
	"context"
	"database/sql"
	"io"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	gnet "github.com/shirou/gopsutil/v3/net"
	"github.com/slymanmrcan/sentinel/internal/config"
	"github.com/slymanmrcan/sentinel/internal/store"
)

func closeTestDB(t *testing.T, db io.Closer) {
	t.Helper()
	if err := db.Close(); err != nil {
		t.Errorf("close test database: %v", err)
	}
}

func TestRatesRequireComparableCounters(t *testing.T) {
	before := byteCounters{"a": {100, 200}, "b": {50, 80}}
	now := byteCounters{"a": {250, 210}, "b": {50, 80}}
	if in, out, ok := now.rates(before, 5); !ok || in != 30 || out != 2 {
		t.Fatalf("rates = %v, %v, %t", in, out, ok)
	}
	if _, _, ok := now.rates(before, 0); ok {
		t.Fatal("accepted zero sampling interval")
	}
	for _, changed := range []byteCounters{
		nil, {"a": {250, 210}}, {"a": {250, 210}, "c": {50, 80}},
		{"a": {10, 200}, "b": {500, 80}}, {"a": {250, 210}, "b": {50, 79}},
	} {
		if in, out, ok := changed.rates(before, 5); ok || in != 0 || out != 0 {
			t.Fatalf("invalid pair produced rates for %v", changed)
		}
	}
}

func TestIndependentRateRecovery(t *testing.T) {
	var previous ioSample
	step := func(network, disks byteCounters, missing ...string) store.Metric {
		t.Helper()
		sample := ioSample{at: previous.at.Add(5 * time.Second), network: network, disks: disks}
		var m store.Metric
		sample.applyRates(previous, &m)
		previous = sample
		if !slices.Equal(m.Unavailable, missing) {
			t.Fatalf("unavailable = %v, want %v", m.Unavailable, missing)
		}
		return m
	}
	net := byteCounters{"eth0": {100, 50}}
	disk := byteCounters{"sda": {200, 70}}
	first := step(net, disk, "network_rate", "disk_io")
	if first.NetRxTotal != 100 || first.NetTxTotal != 50 {
		t.Fatalf("first totals lost: %+v", first)
	}
	step(net, disk) // Valid zero traffic.
	busy := byteCounters{"sda": {250, 75}}
	if m := step(nil, busy, "network"); m.DiskReadBps != 10 || m.DiskWriteBps != 1 {
		t.Fatalf("network failure affected disk: %+v", m)
	}
	step(net, busy, "network_rate")
	more := byteCounters{"eth0": {150, 55}}
	if m := step(more, nil, "disk_io"); m.NetRxBps != 10 || m.NetTxBps != 1 {
		t.Fatalf("disk failure affected network: %+v", m)
	}
	step(more, busy, "disk_io")
	step(net, busy, "network_rate") // Counter reset.
	step(more, busy)
}

func TestContainerIntervalPersists(t *testing.T) {
	ctx := context.Background()
	dataStore, err := store.Open(filepath.Join(t.TempDir(), "interval.db"))
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = dataStore.Close() })

	collector := New(dataStore, config.Config{ContainerInterval: 30 * time.Second})
	if err := collector.SetContainerInterval(ctx, 45); err != nil {
		t.Fatalf("SetContainerInterval() error = %v", err)
	}
	reloaded := New(dataStore, config.Config{ContainerInterval: 30 * time.Second})
	if err := reloaded.LoadSettings(ctx); err != nil {
		t.Fatalf("LoadSettings() error = %v", err)
	}
	if got := reloaded.ContainerInterval(); got != 45*time.Second {
		t.Fatalf("ContainerInterval() = %v, want 45s", got)
	}
	if err := reloaded.SetContainerInterval(ctx, 20); err == nil {
		t.Fatal("SetContainerInterval(20) error = nil, want validation error")
	}
}

func TestSelectedNetworkCounters(t *testing.T) {
	counters := []gnet.IOCountersStat{
		{Name: "eth0", BytesRecv: 100, BytesSent: 40},
		{Name: "docker0", BytesRecv: 500, BytesSent: 300},
		{Name: "tailscale0", BytesRecv: 25, BytesSent: 10},
	}
	selected := selectedNetworkCounters(counters, []string{"eth0", "tailscale0"})
	if len(selected) != 2 || selected["eth0"] != [2]uint64{100, 40} || selected["tailscale0"] != [2]uint64{25, 10} {
		t.Fatalf("wrong network selection: %v", selected)
	}
	if selectedNetworkCounters(counters, []string{"eth0", "missing0"}) != nil {
		t.Fatal("accepted incomplete interface selection")
	}

}

func TestHasUnavailable(t *testing.T) {
	if !hasUnavailable([]string{"network", "cpu"}, "cpu", "memory") {
		t.Fatal("hasUnavailable() did not find cpu")
	}
	if hasUnavailable([]string{"network"}, "cpu", "memory") {
		t.Fatal("hasUnavailable() returned true for unrelated fields")
	}
}

func TestProcessCPUSecondsPreservesLinuxIODelay(t *testing.T) {
	times := cpu.TimesStat{User: 2, System: 0.5, Iowait: 0.25}
	if got := processCPUSeconds(&times); got != 2.75 {
		t.Fatalf("processCPUSeconds() = %v, want 2.75", got)
	}
}

func TestProcessCPUPercentUsesSamplingWindow(t *testing.T) {
	if got := processCPUPercent(14, 10, 2); got != 200 {
		t.Fatalf("processCPUPercent() = %v, want 200", got)
	}
	if got := processCPUPercent(2, 10, 2); got != 0 {
		t.Fatalf("processCPUPercent() after reset = %v, want 0", got)
	}
}

func TestAlertsIgnoreOnlyUnavailableMetric(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "alerts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestDB(t, db)
	c := New(db, config.Config{})
	c.evaluateAlerts(context.Background(), store.Metric{Timestamp: time.Now(), CPUPercent: 95, RAMPercent: 99, Unavailable: []string{"memory"}})
	events, err := db.AlertEvents(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Metric != "cpu" {
		t.Fatalf("unavailable metric affected alarms: %+v", events)
	}
}

func TestPartialCollectionStillStoresHistoryAndRaisesOtherAlerts(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "partial.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestDB(t, db)
	c := New(db, config.Config{})
	c.recordMetric(context.Background(), store.Metric{Timestamp: time.Now(), CPUPercent: 95, Unavailable: []string{"swap"}})
	events, err := db.AlertEvents(context.Background(), 10)
	if err != nil || len(events) != 1 || events[0].Metric != "cpu" {
		t.Fatalf("CPU alert lost because swap is missing: %+v %v", events, err)
	}
	history, err := db.History(context.Background(), "1h")
	if err != nil || len(history) != 1 || history[0].CPUPercent != 95 {
		t.Fatalf("valid history lost: %+v %v", history, err)
	}
}

func TestCurrentMarksOldSamplesStaleWithoutMutatingCache(t *testing.T) {
	c := New(nil, config.Config{})
	c.current = store.Metric{Timestamp: time.Now().Add(-5 * time.Minute)}
	if !hasUnavailable(c.Current().Unavailable, "stale") {
		t.Fatal("old sample not marked stale")
	}
	if len(c.current.Unavailable) != 0 {
		t.Fatal("reading current mutated cache")
	}
	c.current.Timestamp = time.Now()
	if hasUnavailable(c.Current().Unavailable, "stale") {
		t.Fatal("fresh sample marked stale")
	}
}

func TestMetricWriteFailureDoesNotPreventAlertEvaluation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "failed-write.db")
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestDB(t, db)
	connection, err := sql.Open("duckdb", path)
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestDB(t, connection)
	// Make only metric persistence fail; alert rules/events remain writable.
	if _, err := connection.Exec("DROP TABLE metrics"); err != nil {
		t.Fatal(err)
	}
	c := New(db, config.Config{})
	c.recordMetric(context.Background(), store.Metric{Timestamp: time.Now(), CPUPercent: 95})
	events, err := db.AlertEvents(context.Background(), 10)
	if err != nil || len(events) != 1 {
		t.Fatalf("metric write failure suppressed alert: %+v %v", events, err)
	}
	if !hasUnavailable(c.Current().Unavailable, "history") {
		t.Fatal("failed persistence was not exposed")
	}
}
