package monitor

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/shirou/gopsutil/v3/disk"
)

// The Linux sysfs device link distinguishes hardware-backed devices
// (including VM disks and NICs) from software layers.
func (c *Collector) hardwareDevices(class string) ([]string, error) {
	if runtime.GOOS != "linux" {
		return nil, nil // Preserve the platform's unfiltered gopsutil counters.
	}
	root := c.cfg.HostSys
	if root == "" {
		root = "/sys"
	}
	dir := filepath.Join(root, class)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		_, err := os.Stat(filepath.Join(dir, entry.Name(), "device"))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		names = append(names, entry.Name())
	}
	if len(names) == 0 {
		// An empty filter would silently include every virtual device.
		return nil, fmt.Errorf("no hardware devices in %s", dir)
	}
	return names, nil
}

func (c *Collector) diskCounters() byteCounters {
	// /sys/block lists whole disks, not their partitions.
	names, err := c.hardwareDevices("block")
	if err != nil {
		return nil
	}
	counters, err := disk.IOCounters(names...)
	if err != nil {
		return nil
	}
	result := make(byteCounters, len(counters))
	for name, counter := range counters {
		result[name] = [2]uint64{counter.ReadBytes, counter.WriteBytes}
	}
	return result
}

func (c *Collector) networkBytes() byteCounters {
	counters, err := c.networkCounters()
	if err != nil {
		return nil
	}
	names := c.cfg.NetworkInterfaces
	if len(names) == 0 {
		names, err = c.hardwareDevices("class/net")
		if err != nil {
			return nil
		}
	}
	return selectedNetworkCounters(counters, names)
}
