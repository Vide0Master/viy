// Package config loads the agent YAML file.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server      string        `yaml:"server"`
	Token       string        `yaml:"token"`
	Fingerprint string        `yaml:"fingerprint"`
	Interval    time.Duration `yaml:"interval"`
	Host        struct {
		Enabled bool `yaml:"enabled"`
	} `yaml:"host"`
	// Checks lets the aggregator assign probes, which reach anything this machine can.
	Checks struct {
		Enabled bool `yaml:"enabled"`
	} `yaml:"checks"`
	// Docker lets container checks read the Docker socket. Whoever can use that
	// socket controls the host, so it is off until asked for.
	Docker struct {
		Enabled bool   `yaml:"enabled"`
		Socket  string `yaml:"socket"`
	} `yaml:"docker"`
}

// Load reads path. Unknown keys are errors, so typos do not pass silently.
// VIY_SERVER, VIY_TOKEN and VIY_FINGERPRINT override the file; with VIY_SERVER set it may be absent.
func Load(path string) (Config, error) {
	var c Config
	c.Interval = time.Second
	c.Host.Enabled = true
	c.Checks.Enabled = true
	c.Docker.Socket = "/var/run/docker.sock"
	data, err := os.ReadFile(path)
	if err != nil && !(errors.Is(err, os.ErrNotExist) && os.Getenv("VIY_SERVER") != "") {
		return c, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	for name, field := range map[string]*string{"VIY_SERVER": &c.Server, "VIY_TOKEN": &c.Token, "VIY_FINGERPRINT": &c.Fingerprint} {
		if v := os.Getenv(name); v != "" {
			*field = v
		}
	}
	if v := os.Getenv("VIY_DOCKER"); v != "" {
		if c.Docker.Enabled, err = strconv.ParseBool(v); err != nil {
			return c, fmt.Errorf("VIY_DOCKER must be true or false, got %q", v)
		}
	}
	err = nil
	switch {
	case c.Server == "":
		err = errors.New("server is required (server: in the file, or VIY_SERVER)")
	case c.Token == "":
		err = errors.New("token is required (token: in the file, or VIY_TOKEN)")
	case c.Interval < time.Second:
		err = fmt.Errorf("interval must be at least 1s, got %s", c.Interval)
	}
	if err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}
