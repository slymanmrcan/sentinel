package monitor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/slymanmrcan/sentinel/internal/config"
	"github.com/slymanmrcan/sentinel/internal/recovery"
)

const maxContainerResponseBytes = 8 << 20

const containerIntervalSettingKey = "container_interval_seconds"

var ErrInvalidContainerInterval = errors.New("container interval must be 15, 30, 45, 60, or 120 seconds")

type ContainerSnapshot struct {
	Enabled     bool              `json:"enabled"`
	Available   bool              `json:"available"`
	Partial     bool              `json:"partial"`
	Message     string            `json:"message,omitempty"`
	CollectedAt *time.Time        `json:"collected_at,omitempty"`
	IntervalSec int               `json:"interval_seconds"`
	Containers  []ContainerMetric `json:"containers"`
}

func validContainerInterval(seconds int) bool {
	switch seconds {
	case 15, 30, 45, 60, 120:
		return true
	default:
		return false
	}
}

type ContainerMetric struct {
	StatsAvailable bool    `json:"stats_available"`
	CPUAvailable   bool    `json:"cpu_available"`
	StatsMessage   string  `json:"stats_message,omitempty"`
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Image          string  `json:"image"`
	State          string  `json:"state"`
	Status         string  `json:"status"`
	CPUPercent     float64 `json:"cpu_percent"`
	MemoryUsed     uint64  `json:"memory_used"`
	MemoryLimit    uint64  `json:"memory_limit"`
	MemoryPercent  float64 `json:"memory_percent"`
	NetRxBytes     uint64  `json:"net_rx_bytes"`
	NetTxBytes     uint64  `json:"net_tx_bytes"`
	PIDs           uint64  `json:"pids"`
}

type containerSource interface {
	Collect(context.Context) ([]ContainerMetric, error)
}

type dockerContainerSource struct {
	baseURL    string
	client     *http.Client
	previousMu sync.Mutex
	previous   map[string]dockerCPUStats
	// Recovers a panicking stats request; other containers keep their stats.
	statsPanics recovery.Guard
}

type dockerContainer struct {
	ID     string   `json:"Id"`
	Names  []string `json:"Names"`
	Image  string   `json:"Image"`
	State  string   `json:"State"`
	Status string   `json:"Status"`
}

type dockerStats struct {
	CPUStats    dockerCPUStats    `json:"cpu_stats"`
	PreCPUStats dockerCPUStats    `json:"precpu_stats"`
	MemoryStats dockerMemoryStats `json:"memory_stats"`
	Networks    map[string]struct {
		RxBytes uint64 `json:"rx_bytes"`
		TxBytes uint64 `json:"tx_bytes"`
	} `json:"networks"`
	PIDsStats struct {
		Current uint64 `json:"current"`
	} `json:"pids_stats"`
}

type dockerCPUStats struct {
	CPUUsage struct {
		TotalUsage  uint64   `json:"total_usage"`
		PercpuUsage []uint64 `json:"percpu_usage"`
	} `json:"cpu_usage"`
	SystemCPUUsage uint64 `json:"system_cpu_usage"`
	OnlineCPUs     uint64 `json:"online_cpus"`
}

type dockerMemoryStats struct {
	Usage uint64            `json:"usage"`
	Limit uint64            `json:"limit"`
	Stats map[string]uint64 `json:"stats"`
}

func newContainerSource(cfg config.Config) (containerSource, bool) {
	if !cfg.ContainerMetrics {
		return nil, false
	}
	if cfg.ContainerAPIURL != "" {
		return &dockerContainerSource{
			baseURL: cfg.ContainerAPIURL,
			client: &http.Client{
				Timeout: 8 * time.Second,
				// Keep both reads on the configured proxy and its allowed paths.
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			},
			statsPanics: recovery.Guard{Name: "container stats"},
		}, true
	}
	if cfg.DockerSocket == "disabled" {
		return nil, true
	}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "unix", cfg.DockerSocket)
		},
	}
	return &dockerContainerSource{
		baseURL:     "http://docker",
		client:      &http.Client{Transport: transport, Timeout: 8 * time.Second},
		statsPanics: recovery.Guard{Name: "container stats"},
	}, true
}

func (s *dockerContainerSource) Collect(ctx context.Context) ([]ContainerMetric, error) {
	var containers []dockerContainer
	if err := s.getJSON(ctx, "/containers/json?all=true", &containers); err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	// Keep every container's state, even when its stats cannot be sampled.
	sort.Slice(containers, func(i, j int) bool { return containers[i].ID < containers[j].ID })
	statsByIndex := make([]dockerStats, len(containers))
	errorsByIndex := make([]error, len(containers))
	semaphore := make(chan struct{}, 8)
	var waitGroup sync.WaitGroup
	statsCount := 0
	for index, container := range containers {
		if container.State != "running" {
			continue
		}
		if statsCount >= 64 {
			errorsByIndex[index] = fmt.Errorf("stats collection limited to 64 running containers")
			continue
		}
		statsCount++
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			select {
			case semaphore <- struct{}{}:
			case <-ctx.Done():
				errorsByIndex[index] = ctx.Err()
				return
			}
			defer func() { <-semaphore }()
			panicked := s.statsPanics.Do(func() {
				var stats dockerStats
				path := "/containers/" + url.PathEscape(container.ID) + "/stats?stream=false&one-shot=true"
				if err := s.getJSON(ctx, path, &stats); err != nil {
					errorsByIndex[index] = fmt.Errorf("stats for container %s: %w", shortContainerID(container.ID), err)
					return
				}
				statsByIndex[index] = stats
			})
			if panicked {
				errorsByIndex[index] = fmt.Errorf("stats for container %s: internal error", shortContainerID(container.ID))
			}
		}()
	}
	waitGroup.Wait()
	result := make([]ContainerMetric, len(containers))
	func() {
		s.previousMu.Lock()
		// Deferred so a recovered panic cannot block the next collection.
		defer s.previousMu.Unlock()
		nextPrevious := make(map[string]dockerCPUStats, len(containers))
		for index, container := range containers {
			if container.State != "running" || errorsByIndex[index] != nil {
				result[index] = containerMetricFromDocker(container, dockerStats{})
				result[index].StatsAvailable = false
				if errorsByIndex[index] != nil {
					result[index].StatsMessage = "Stats unavailable"
				}
				continue
			}
			stats := statsByIndex[index]
			previous, ok := s.previous[container.ID]
			if !ok {
				previous = stats.CPUStats
			}
			stats.PreCPUStats = previous
			result[index] = containerMetricFromDocker(container, stats)
			result[index].CPUAvailable = ok && stats.CPUStats.CPUUsage.TotalUsage >= previous.CPUUsage.TotalUsage && stats.CPUStats.SystemCPUUsage > previous.SystemCPUUsage
			nextPrevious[container.ID] = stats.CPUStats
		}
		s.previous = nextPrevious
	}()
	sort.Slice(result, func(i, j int) bool {
		if result[i].CPUPercent == result[j].CPUPercent {
			return result[i].Name < result[j].Name
		}
		return result[i].CPUPercent > result[j].CPUPercent
	})
	return result, errors.Join(errorsByIndex...)
}

func (s *dockerContainerSource) getJSON(ctx context.Context, path string, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+path, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/json")
	response, err := s.client.Do(request)
	if err != nil {
		return err
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			log.Printf("closing Docker API response: %v", err)
		}
	}()
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return fmt.Errorf("unexpected Docker API status: %s", response.Status)
	}
	decoder := json.NewDecoder(io.LimitReader(response.Body, maxContainerResponseBytes))
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("multiple JSON values in Docker API response")
	}
	return nil
}

func containerMetricFromDocker(container dockerContainer, stats dockerStats) ContainerMetric {
	name := shortContainerID(container.ID)
	if len(container.Names) > 0 && strings.TrimPrefix(container.Names[0], "/") != "" {
		name = strings.TrimPrefix(container.Names[0], "/")
	}
	used := dockerMemoryUsage(stats.MemoryStats)
	var memoryPercent float64
	if stats.MemoryStats.Limit > 0 {
		memoryPercent = float64(used) / float64(stats.MemoryStats.Limit) * 100
	}
	var rxBytes, txBytes uint64
	for _, network := range stats.Networks {
		rxBytes += network.RxBytes
		txBytes += network.TxBytes
	}
	return ContainerMetric{
		StatsAvailable: true,
		ID:             shortContainerID(container.ID),
		Name:           name,
		Image:          container.Image,
		State:          container.State,
		Status:         container.Status,
		CPUPercent:     dockerCPUPercent(stats.CPUStats, stats.PreCPUStats),
		MemoryUsed:     used,
		MemoryLimit:    stats.MemoryStats.Limit,
		MemoryPercent:  memoryPercent,
		NetRxBytes:     rxBytes,
		NetTxBytes:     txBytes,
		PIDs:           stats.PIDsStats.Current,
	}
}

func dockerCPUPercent(current, previous dockerCPUStats) float64 {
	if current.CPUUsage.TotalUsage < previous.CPUUsage.TotalUsage || current.SystemCPUUsage < previous.SystemCPUUsage {
		return 0
	}
	cpuDelta := current.CPUUsage.TotalUsage - previous.CPUUsage.TotalUsage
	systemDelta := current.SystemCPUUsage - previous.SystemCPUUsage
	if cpuDelta == 0 || systemDelta == 0 {
		return 0
	}
	cores := current.OnlineCPUs
	if cores == 0 {
		cores = uint64(len(current.CPUUsage.PercpuUsage))
	}
	if cores == 0 {
		cores = 1
	}
	return float64(cpuDelta) / float64(systemDelta) * float64(cores) * 100
}

func dockerMemoryUsage(memory dockerMemoryStats) uint64 {
	cache := memory.Stats["inactive_file"]
	if cache == 0 {
		cache = memory.Stats["total_inactive_file"]
	}
	if cache <= memory.Usage {
		return memory.Usage - cache
	}
	return memory.Usage
}

func shortContainerID(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}
