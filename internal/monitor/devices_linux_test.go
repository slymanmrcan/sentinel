package monitor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/slymanmrcan/sentinel/internal/config"
	"github.com/slymanmrcan/sentinel/internal/store"
)

func TestWholeDiskCounters(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"block/sda/device", "block/sda/sda1", "block/nvme0n1/device", "block/nvme0n1/nvme0n1p1", "block/loop0", "block/dm-0", "block/md0"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOST_PROC", root)
	t.Setenv("HOST_SYS", root)
	stats := `8 0 sda 1 0 12 0 1 0 30 0 0 0 0
8 1 sda1 1 0 12 0 1 0 30 0 0 0 0
259 0 nvme0n1 1 0 8 0 1 0 50 0 0 0 0
259 1 nvme0n1p1 1 0 8 0 1 0 50 0 0 0 0
7 0 loop0 1 0 1 0 1 0 1 0 0 0 0
253 0 dm-0 1 0 8 0 1 0 50 0 0 0 0
9 0 md0 1 0 8 0 1 0 50 0 0 0 0
`
	if err := os.WriteFile(filepath.Join(root, "diskstats"), []byte(stats), 0644); err != nil {
		t.Fatal(err)
	}
	c := New(nil, config.Config{HostSys: root, HostProc: root})
	c.sampleThroughput(&store.Metric{})
	got := c.lastSample.disks
	if len(got) != 2 || got["sda"] != [2]uint64{12 * 512, 30 * 512} || got["nvme0n1"] != [2]uint64{8 * 512, 50 * 512} {
		t.Fatalf("expected two whole disks once, got %v", got)
	}
	c.cfg.HostSys = t.TempDir()
	c.sampleThroughput(&store.Metric{})
	if len(c.lastSample.disks) != 0 {
		t.Fatal("missing sysfs must not enable all disk counters")
	}
}
