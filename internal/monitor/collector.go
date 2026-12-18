package monitor

import (
	"context"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/load"
	"github.com/shirou/gopsutil/v3/mem"
	gnet "github.com/shirou/gopsutil/v3/net"
	"github.com/slymanmrcan/sentinel/internal/config"
	"github.com/slymanmrcan/sentinel/internal/recovery"
	"github.com/slymanmrcan/sentinel/internal/store"
)

type Collector struct {
	// Set before Start; the observer must be nonblocking.
	AlertObserver func(store.Metric, []store.AlertRule)
	store         *store.Store
	cfg           config.Config
	current       store.Metric
	mu            sync.RWMutex

	throughputMu sync.Mutex
	lastSample   ioSample
	processMu    sync.Mutex
	processes    map[int32]processSample
	detailsMu    sync.Mutex
	details      SystemDetails
	containerMu  sync.RWMutex
	containers   ContainerSnapshot
	containerSrc containerSource
	systemd      *SystemdMonitor
	intervalMu   sync.RWMutex
	interval     time.Duration
	intervalSet  chan struct{}
	lastAnomaly  map[string]time.Time
	lastAlert    map[string]time.Time

	// Host sampling period; tests shorten it.
	sampleInterval time.Duration
	// A panicking iteration is recovered so the loops keep running.
	collectPanics   recovery.Guard
	containerPanics recovery.Guard
}

// Each pair holds RX/TX or read/write bytes for one device. Comparing devices
// individually prevents one counter reset from being hidden by another's growth.
type byteCounters map[string][2]uint64

type ioSample struct {
	at             time.Time
	network, disks byteCounters
}

func New(dataStore *store.Store, cfg config.Config) *Collector {
	containerSrc, containerEnabled := newContainerSource(cfg)
	message := "Container metrics are disabled"
	if containerEnabled && containerSrc == nil {
		message = "Set CONTAINER_API_URL to a restricted Docker API proxy to collect container metrics"
		log.Print(message)
	}
	interval := cfg.ContainerInterval
	if interval == 0 {
		interval = 30 * time.Second
	}
	return &Collector{
		store:        dataStore,
		cfg:          cfg,
		processes:    make(map[int32]processSample),
		containerSrc: containerSrc,
		systemd:      NewSystemdMonitor(cfg.SystemdUnits, cfg.SystemdLogLines, cfg.HostRoot),
		interval:     interval,
		intervalSet:  make(chan struct{}, 1),
		containers: ContainerSnapshot{
			Enabled: containerEnabled, Message: message,
			IntervalSec: int(interval / time.Second), Containers: []ContainerMetric{},
		},
		lastAnomaly:     make(map[string]time.Time),
		lastAlert:       make(map[string]time.Time),
		sampleInterval:  30 * time.Second,
		collectPanics:   recovery.Guard{Name: "telemetry loop"},
		containerPanics: recovery.Guard{Name: "container loop"},
	}
}

func (c *Collector) Start(ctx context.Context) {
	containerDone := make(chan struct{})
	go func() { defer close(containerDone); c.runContainers(ctx) }()
	defer func() { <-containerDone }()
	c.collectPanics.Do(func() { c.collect(ctx) })
	ticker := time.NewTicker(c.sampleInterval)
	defer ticker.Stop()
	pruneTicker := time.NewTicker(time.Hour)
	defer pruneTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.collectPanics.Do(func() { c.collect(ctx) })
		case <-pruneTicker.C:
			c.collectPanics.Do(func() {
				if err := c.store.Prune(ctx); err != nil {
					log.Printf("telemetry prune failed: %v", err)
				}
			})
		}
	}
}

func (c *Collector) runContainers(ctx context.Context) {
	c.containerPanics.Do(func() { c.collectContainers(ctx) })
	timer := time.NewTimer(c.ContainerInterval())
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			c.containerPanics.Do(func() { c.collectContainers(ctx) })
			timer.Reset(c.ContainerInterval())
		case <-c.intervalSet:
			timer.Stop()
			timer.Reset(c.ContainerInterval())
		}
	}
}

func (c *Collector) Containers() ContainerSnapshot {
	c.containerMu.RLock()
	defer c.containerMu.RUnlock()
	snapshot := c.containers
	snapshot.IntervalSec = int(c.ContainerInterval() / time.Second)
	snapshot.Containers = make([]ContainerMetric, len(c.containers.Containers))
	copy(snapshot.Containers, c.containers.Containers)
	return snapshot
}

func (c *Collector) collectContainers(ctx context.Context) {
	if c.containerSrc == nil {
		return
	}
	collectCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	collectedAt := time.Now()
	containers, err := c.containerSrc.Collect(collectCtx)
	snapshot := ContainerSnapshot{
		Enabled: true, Available: containers != nil, Partial: containers != nil && err != nil, CollectedAt: &collectedAt,
		IntervalSec: int(c.ContainerInterval() / time.Second), Containers: containers,
	}
	if containers == nil {
		snapshot.Containers = []ContainerMetric{}
	}
	if err != nil {
		snapshot.Message = "Docker metrics are currently unavailable"
		if snapshot.Partial {
			snapshot.Message = "Some container stats are unavailable; other measurements are shown"
		}
		log.Printf("container metric collection failed: %v", err)
	}
	c.containerMu.Lock()
	c.containers = snapshot
	c.containerMu.Unlock()
}

func (c *Collector) LoadSettings(ctx context.Context) error {
	raw, found, err := c.store.Setting(ctx, containerIntervalSettingKey)
	if err != nil || !found {
		return err
	}
	seconds, err := strconv.Atoi(raw)
	if err != nil || !validContainerInterval(seconds) {
		return fmt.Errorf("load saved container interval %q: %w", raw, ErrInvalidContainerInterval)
	}
	c.setContainerInterval(time.Duration(seconds) * time.Second)
	return nil
}

func (c *Collector) SetContainerInterval(ctx context.Context, seconds int) error {
	if !validContainerInterval(seconds) {
		return ErrInvalidContainerInterval
	}
	if err := c.store.SetSetting(ctx, containerIntervalSettingKey, strconv.Itoa(seconds)); err != nil {
		return err
	}
	c.setContainerInterval(time.Duration(seconds) * time.Second)
	return nil
}

func (c *Collector) ContainerInterval() time.Duration {
	c.intervalMu.RLock()
	defer c.intervalMu.RUnlock()
	return c.interval
}

func (c *Collector) setContainerInterval(interval time.Duration) {
	c.intervalMu.Lock()
	c.interval = interval
	c.intervalMu.Unlock()
	select {
	case c.intervalSet <- struct{}{}:
	default:
	}
}

func (c *Collector) Current() store.Metric {
	c.mu.RLock()
	defer c.mu.RUnlock()
	metric := c.current
	metric.Unavailable = append([]string(nil), metric.Unavailable...)
	metric.Filesystems = append([]store.Filesystem(nil), metric.Filesystems...)
	if !freshMetric(metric.Timestamp, time.Now()) {
		metric.Unavailable = append(metric.Unavailable, "stale")
	}
	return metric
}

func freshMetric(at, now time.Time) bool {
	return !at.IsZero() && now.Sub(at) >= -5*time.Second && now.Sub(at) <= 90*time.Second
}

func (c *Collector) collect(ctx context.Context) {
	c.recordMetric(ctx, c.snapshot())
}

func (c *Collector) recordMetric(ctx context.Context, metric store.Metric) {
	// Alert evaluation must not depend on successfully persisting a sample.
	c.evaluateAlerts(ctx, metric)
	if err := c.store.InsertMetric(ctx, metric); err != nil {
		log.Printf("metric insert failed: %v", err)
		metric.Unavailable = append(metric.Unavailable, "history")
	} else {
		c.evaluateAnomalies(ctx, metric)
	}
	c.mu.Lock()
	c.current = metric
	c.mu.Unlock()
}

func (c *Collector) snapshot() store.Metric {
	unavailable := make([]string, 0)
	cpuValues, cpuErr := cpu.Percent(0, false)
	cpuPercent := firstFloat(cpuValues)
	if cpuErr != nil || len(cpuValues) == 0 {
		unavailable = append(unavailable, "cpu")
	}
	cpuCores, _ := cpu.Counts(true)
	cpuModel := "Unknown CPU"
	if info, err := cpu.Info(); err == nil && len(info) > 0 {
		cpuModel = info[0].ModelName
	}

	var ramPercent float64
	var ramUsed, ramTotal uint64
	if stat, err := mem.VirtualMemory(); err == nil && stat != nil {
		ramPercent, ramUsed, ramTotal = stat.UsedPercent, stat.Used, stat.Total
	} else {
		unavailable = append(unavailable, "memory")
	}

	var swapPercent float64
	var swapUsed, swapTotal uint64
	if stat, err := mem.SwapMemory(); err == nil && stat != nil {
		swapPercent, swapUsed, swapTotal = stat.UsedPercent, stat.Used, stat.Total
	} else {
		unavailable = append(unavailable, "swap")
	}

	diskPath := c.cfg.HostRoot
	if diskPath == "" {
		diskPath = "/"
	}
	var diskPercent float64
	var diskUsed, diskTotal uint64
	if stat, err := disk.Usage(diskPath); err == nil && stat != nil {
		diskPercent, diskUsed, diskTotal = stat.UsedPercent, stat.Used, stat.Total
	} else {
		unavailable = append(unavailable, "disk")
	}
	filesystems, filesystemErr := c.filesystems()
	if filesystemErr != nil {
		unavailable = append(unavailable, "filesystems")
	}

	hostName, osName := "sentinel", "Unknown OS"
	var uptime, processes uint64
	if stat, err := host.Info(); err == nil && stat != nil {
		hostName = stat.Hostname
		osName = strings.TrimSpace(stat.OS + " " + stat.Platform)
		uptime, processes = stat.Uptime, stat.Procs
	} else {
		unavailable = append(unavailable, "host")
	}
	osName = c.hostOS(osName)

	var load1, load5, load15 float64
	if stat, err := load.Avg(); err == nil && stat != nil {
		load1, load5, load15 = stat.Load1, stat.Load5, stat.Load15
	} else {
		unavailable = append(unavailable, "load")
	}
	cpuTemp, tempAvailable := c.cpuTemperature()
	if !tempAvailable {
		unavailable = append(unavailable, "cpu_temp")
	}

	metric := store.Metric{
		Timestamp:   time.Now(),
		CPUPercent:  cpuPercent,
		CPUCores:    cpuCores,
		CPUModel:    cpuModel,
		CPUTemp:     cpuTemp,
		Load1:       load1,
		Load5:       load5,
		Load15:      load15,
		RAMPercent:  ramPercent,
		RAMUsed:     ramUsed,
		RAMTotal:    ramTotal,
		SwapPercent: swapPercent,
		SwapUsed:    swapUsed,
		SwapTotal:   swapTotal,
		DiskPercent: diskPercent,
		DiskUsed:    diskUsed,
		DiskTotal:   diskTotal,
		Filesystems: filesystems,
		OS:          osName,
		HostName:    hostName,
		Uptime:      uptime,
		Processes:   processes,
		Unavailable: unavailable,
	}
	c.sampleThroughput(&metric)
	return metric
}

func firstFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	return values[0]
}

func (c *Collector) sampleThroughput(metric *store.Metric) {
	current := ioSample{network: c.networkBytes(), disks: c.diskCounters()}

	c.throughputMu.Lock()
	current.at = time.Now()
	previous := c.lastSample
	c.lastSample = current
	c.throughputMu.Unlock()
	current.applyRates(previous, metric)
}

func (current ioSample) applyRates(previous ioSample, metric *store.Metric) {
	elapsed := current.at.Sub(previous.at).Seconds()
	for _, pair := range current.network {
		metric.NetRxTotal += pair[0]
		metric.NetTxTotal += pair[1]
	}
	var ok bool
	metric.NetRxBps, metric.NetTxBps, ok = current.network.rates(previous.network, elapsed)
	if len(current.network) == 0 {
		metric.Unavailable = append(metric.Unavailable, "network")
	} else if !ok {
		metric.Unavailable = append(metric.Unavailable, "network_rate")
	}
	metric.DiskReadBps, metric.DiskWriteBps, ok = current.disks.rates(previous.disks, elapsed)
	if !ok {
		metric.Unavailable = append(metric.Unavailable, "disk_io")
	}
}

func (current byteCounters) rates(previous byteCounters, seconds float64) (float64, float64, bool) {
	if seconds <= 0 || len(current) == 0 || len(current) != len(previous) {
		return 0, 0, false
	}
	var in, out uint64
	for name, now := range current {
		before, found := previous[name]
		if !found || now[0] < before[0] || now[1] < before[1] {
			return 0, 0, false
		}
		in += now[0] - before[0]
		out += now[1] - before[1]
	}
	return float64(in) / seconds, float64(out) / seconds, true
}

func selectedNetworkCounters(counters []gnet.IOCountersStat, selected []string) byteCounters {
	wanted := make(map[string]bool, len(selected))
	for _, name := range selected {
		wanted[name] = true
	}
	result := make(byteCounters)
	for _, counter := range counters {
		if len(wanted) == 0 || wanted[counter.Name] {
			result[counter.Name] = [2]uint64{counter.BytesRecv, counter.BytesSent}
		}
	}
	if len(result) < len(wanted) {
		return nil
	}
	return result
}

func hasUnavailable(unavailable []string, names ...string) bool {
	lookup := make(map[string]bool, len(unavailable))
	for _, name := range unavailable {
		lookup[name] = true
	}
	for _, name := range names {
		if lookup[name] {
			return true
		}
	}
	return false
}

func (c *Collector) evaluateAnomalies(ctx context.Context, metric store.Metric) {
	values := map[string]float64{
		"cpu": metric.CPUPercent, "memory": metric.RAMPercent,
		"disk": metric.DiskPercent, "swap": metric.SwapPercent,
		"load": metric.Load1,
	}
	for name, value := range values {
		if hasUnavailable(metric.Unavailable, name) {
			continue
		}
		baseline, err := c.store.Baseline(ctx, name)
		if err != nil || baseline.Count < 12 || baseline.StdDev < 0.01 {
			continue
		}
		zScore := (value - baseline.Mean) / baseline.StdDev
		if math.Abs(zScore) < 3 || time.Since(c.lastAnomaly[name]) < 10*time.Minute {
			continue
		}
		severity := "warning"
		if math.Abs(zScore) >= 5 {
			severity = "critical"
		}
		anomaly := store.Anomaly{
			ID:           randomID(),
			Timestamp:    metric.Timestamp,
			Metric:       name,
			Severity:     severity,
			Value:        value,
			BaselineMean: baseline.Mean,
			ZScore:       zScore,
			Message:      fmt.Sprintf("%s value %.2f is unusual for the current baseline", metricLabel(name), value),
		}
		if err := c.store.InsertAnomaly(ctx, anomaly); err == nil {
			c.lastAnomaly[name] = time.Now()
			c.log(ctx, "WARN", anomaly.Message, "anomaly")
		}
	}
}

func metricLabel(metric string) string {
	switch metric {
	case "cpu":
		return "CPU"
	case "memory":
		return "Memory"
	case "disk":
		return "Disk"
	case "swap":
		return "Swap"
	case "load":
		return "Load"
	default:
		return metric
	}
}

func (c *Collector) evaluateAlerts(ctx context.Context, metric store.Metric) {
	rules, err := c.store.AlertRules(ctx)
	if err != nil {
		log.Printf("alert rules unavailable: %v", err)
		return
	}
	if c.AlertObserver != nil {
		c.AlertObserver(metric, rules)
	}
	values := map[string]float64{
		"cpu": metric.CPUPercent, "memory": metric.RAMPercent,
		"disk": metric.DiskPercent, "swap": metric.SwapPercent,
	}
	for _, rule := range rules {
		value, supported := values[rule.Metric]
		if !supported || hasUnavailable(metric.Unavailable, rule.Metric) {
			continue
		}
		if !rule.Enabled || value < rule.Threshold || time.Since(c.lastAlert[rule.ID]) < 10*time.Minute {
			continue
		}
		event := store.AlertEvent{
			ID:        randomID(),
			Timestamp: metric.Timestamp,
			RuleID:    rule.ID,
			RuleName:  rule.Name,
			Metric:    rule.Metric,
			Value:     value,
			Severity:  rule.Severity,
			Message:   fmt.Sprintf("%s: %.1f%% exceeds %.1f%%", rule.Name, value, rule.Threshold),
		}
		if err := c.store.InsertAlertEvent(ctx, event); err == nil {
			c.lastAlert[rule.ID] = time.Now()
			c.log(ctx, "WARN", event.Message, "alerts")
		} else {
			log.Printf("[WARN] [alerts] %s (event persistence failed: %v)", event.Message, err)
		}
	}
}

func (c *Collector) log(ctx context.Context, level, message, source string) {
	log.Printf("[%s] [%s] %s", level, source, message)
	_ = c.store.InsertLog(ctx, store.LogEntry{
		Timestamp: time.Now(), Level: level, Message: message, Source: source,
	})
}
