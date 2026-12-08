package db

import "context"

// Limits are the shares of a server's disk, memory and processor, in percent, past which
// the administrator is warned; 0 does not warn.
type Limits struct {
	Disk   int `json:"disk"`
	Memory int `json:"memory"`
	CPU    int `json:"cpu"`
}

func (d *DB) Limits(ctx context.Context) (Limits, error) {
	l := Limits{Disk: 90, Memory: 90, CPU: 90}
	return l, d.setting(ctx, "limits", &l)
}

func (d *DB) SaveLimits(ctx context.Context, l Limits) error {
	if l.Disk < 0 || l.Disk > 100 {
		return Invalid{"disk"}
	}
	if l.Memory < 0 || l.Memory > 100 {
		return Invalid{"memory"}
	}
	if l.CPU < 0 || l.CPU > 100 {
		return Invalid{"cpu"}
	}
	return d.saveSetting(ctx, "limits", l)
}
