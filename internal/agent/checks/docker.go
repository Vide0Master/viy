package checks

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/wire"
)

const (
	maxAnswer      = 1 << 20
	eventsRetry    = 5 * time.Second
	watchedActions = `{"type":["container"],"event":["die","start","restart","oom","health_status"]}`
)

// Docker reads the Docker Engine API. It only ever asks; it changes nothing.
type Docker struct{ client *http.Client }

// NewDocker talks to the engine behind a unix socket.
func NewDocker(socket string) *Docker {
	return dockerAt(func(ctx context.Context) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	})
}

func dockerAt(dial func(context.Context) (net.Conn, error)) *Docker {
	return &Docker{&http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return dial(ctx) },
	}}}
}

func (d *Docker) get(ctx context.Context, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker"+path, nil)
	if err != nil {
		return nil, err
	}
	return d.client.Do(req)
}

func (d *Docker) read(ctx context.Context, path string, into any) error {
	res, err := d.get(ctx, path)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(into)
	case http.StatusNotFound:
		return errors.New("no such container")
	}
	return fmt.Errorf("Docker answered %d", res.StatusCode)
}

type inspection struct {
	State struct {
		Status  string
		Running bool
		Health  *struct{ Status string }
	}
	RestartCount uint32
}

type usage struct {
	CPU    cpuTimes `json:"cpu_stats"`
	Before cpuTimes `json:"precpu_stats"`
	Memory struct {
		Usage uint64
		Stats map[string]uint64
	} `json:"memory_stats"`
}

type cpuTimes struct {
	Usage struct {
		Total uint64 `json:"total_usage"`
	} `json:"cpu_usage"`
	System uint64 `json:"system_cpu_usage"`
	CPUs   uint64 `json:"online_cpus"`
}

// probe passes when the container runs and its health check, if any, does not fail.
func (d *Docker) probe(ctx context.Context, name string, r *viyv1.CheckResult) error {
	if d == nil {
		return errors.New("Docker checks are turned off on this agent")
	}
	if !wire.ContainerName.MatchString(name) {
		return errors.New("not a container name")
	}
	start := time.Now()
	var in inspection
	err := d.read(ctx, "/containers/"+name+"/json", &in)
	r.LatencyMs = uint32(time.Since(start).Milliseconds())
	if err != nil {
		return err
	}
	r.Container = &viyv1.Container{State: in.State.Status, Restarts: in.RestartCount}
	switch {
	case !in.State.Running:
		return fmt.Errorf("container is %s", in.State.Status)
	case in.State.Health != nil && in.State.Health.Status == "unhealthy":
		return errors.New("container is unhealthy")
	}
	// The figures are extra: without them the container still runs.
	var u usage
	if d.read(ctx, "/containers/"+name+"/stats?stream=false", &u) == nil {
		cpu, system := float64(u.CPU.Usage.Total)-float64(u.Before.Usage.Total), float64(u.CPU.System)-float64(u.Before.System)
		if cpu > 0 && system > 0 {
			r.Container.CpuPercent = cpu / system * float64(u.CPU.CPUs) * 100
		}
		// File cache is given back when asked, so it is not counted as used.
		if cache := u.Memory.Stats["inactive_file"]; cache <= u.Memory.Usage {
			r.Container.MemoryBytes = u.Memory.Usage - cache
		}
	}
	return nil
}

// maxNames is how many container names an agent tells the aggregator.
const maxNames = 500

// Names lists the containers, stopped ones too, for the admin to pick from.
func (d *Docker) Names(ctx context.Context) ([]string, error) {
	var list []struct{ Names []string }
	if err := d.read(ctx, "/containers/json?all=1", &list); err != nil {
		return nil, err
	}
	var out []string
	for _, c := range list {
		for _, n := range c.Names {
			// "/web" is the container; "/api/db" is a link alias inside another one.
			if n, ok := strings.CutPrefix(n, "/"); ok && wire.ContainerName.MatchString(n) {
				out = append(out, n)
			}
		}
	}
	slices.Sort(out)
	return out[:min(len(out), maxNames)], nil
}

// Watch calls changed with the name of every container that dies, starts or
// changes health, until ctx ends.
func (d *Docker) Watch(ctx context.Context, changed func(kind, target string)) {
	for ctx.Err() == nil {
		d.watchOnce(ctx, changed)
		select {
		case <-ctx.Done():
		case <-time.After(eventsRetry):
		}
	}
}

func (d *Docker) watchOnce(ctx context.Context, changed func(kind, target string)) {
	res, err := d.get(ctx, "/events?filters="+url.QueryEscape(watchedActions))
	if err != nil {
		return
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return
	}
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(nil, maxAnswer)
	for lines.Scan() {
		var event struct {
			Actor struct{ Attributes map[string]string }
		}
		if json.Unmarshal(lines.Bytes(), &event) == nil {
			if name := event.Actor.Attributes["name"]; name != "" {
				changed("docker", name)
			}
		}
	}
}
