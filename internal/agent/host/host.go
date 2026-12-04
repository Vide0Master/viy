// Package host collects metrics of the machine the agent runs on.
package host

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"

	viyv1 "viy/gen/viy/v1"
)

// Collect returns CPU, memory and system disk usage. CPU is measured since the previous call.
func Collect(ctx context.Context) ([]*viyv1.Sample, error) {
	cpus, err := cpu.PercentWithContext(ctx, 0, false)
	if err != nil || len(cpus) == 0 {
		return nil, fmt.Errorf("cpu usage: %w", err)
	}
	vm, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("memory usage: %w", err)
	}
	root := "/"
	if runtime.GOOS == "windows" {
		root = os.Getenv("SystemDrive") + `\`
	}
	du, err := disk.UsageWithContext(ctx, root)
	if err != nil {
		return nil, fmt.Errorf("disk usage of %s: %w", root, err)
	}
	at := time.Now().UnixMilli()
	sample := func(name string, v float64) *viyv1.Sample {
		return &viyv1.Sample{Name: name, UnixMs: at, Value: min(max(v, 0), 100)}
	}
	return []*viyv1.Sample{
		sample("host.cpu.percent", cpus[0]),
		sample("host.mem.percent", vm.UsedPercent),
		sample("host.disk.percent", du.UsedPercent),
	}, nil
}
