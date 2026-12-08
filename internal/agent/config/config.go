// Package config loads and writes the agent YAML file.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	// Path is the file the config came from; "" keeps it in memory only.
	Path        string        `yaml:"-"`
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
		// Exclude names containers this agent does not look at.
		Exclude []string `yaml:"exclude,omitempty"`
	} `yaml:"docker"`
}

var environment = []string{"VIY_SERVER", "VIY_TOKEN", "VIY_FINGERPRINT", "VIY_DOCKER"}

func defaults(path string) Config {
	c := Config{Path: path, Interval: time.Second}
	c.Host.Enabled = true
	c.Checks.Enabled = true
	c.Docker.Socket = "/var/run/docker.sock"
	return c
}

func absent(path string) bool {
	_, err := os.Stat(path)
	return errors.Is(err, os.ErrNotExist)
}

// Load reads path. Unknown keys are errors, so typos do not pass silently.
// Without a file and with VIY_SERVER set, the environment is the config.
func Load(path string) (Config, error) {
	c := defaults(path)
	data, err := os.ReadFile(path)
	fromEnvironment := errors.Is(err, os.ErrNotExist) && os.Getenv("VIY_SERVER") != ""
	if err != nil && !fromEnvironment {
		return c, err
	}
	if fromEnvironment {
		c.Server, c.Token, c.Fingerprint = os.Getenv("VIY_SERVER"), os.Getenv("VIY_TOKEN"), os.Getenv("VIY_FINGERPRINT")
		if v := os.Getenv("VIY_DOCKER"); v != "" {
			if c.Docker.Enabled, err = strconv.ParseBool(v); err != nil {
				return c, fmt.Errorf("VIY_DOCKER must be true or false, got %q", v)
			}
		}
	}
	return Parse(c, data)
}

// Parse lays the YAML over c and checks the result.
func Parse(c Config, data []byte) (Config, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return c, fmt.Errorf("%s: %w", c.Path, err)
	}
	if len(c.Docker.Exclude) == 0 {
		c.Docker.Exclude = nil
	}
	// A file may leave the connection to the environment. The fingerprint goes
	// with the server: it is never put on a server the file names itself.
	if c.Server == "" {
		c.Server = os.Getenv("VIY_SERVER")
		if c.Fingerprint == "" {
			c.Fingerprint = os.Getenv("VIY_FINGERPRINT")
		}
	}
	if c.Token == "" {
		c.Token = os.Getenv("VIY_TOKEN")
	}
	var err error
	switch {
	case c.Server == "":
		err = errors.New("server is required (server: in the file, or VIY_SERVER)")
	case c.Token == "":
		err = errors.New("token is required (token: in the file, or VIY_TOKEN)")
	case c.Interval < time.Second:
		err = fmt.Errorf("interval must be at least 1s, got %s", c.Interval)
	}
	if err != nil {
		return c, fmt.Errorf("%s: %w", c.Path, err)
	}
	return c, nil
}

// Open is Load at start: it creates the file from the environment when there is
// none. The notes are for the log; they never hold a value.
func Open(path string) (Config, []string, error) {
	fresh := absent(path)
	c, err := Load(path)
	if err != nil {
		return c, nil, err
	}
	var notes []string
	if fresh {
		if err := Save(c); err != nil {
			notes = append(notes, fmt.Sprintf("settings cannot be saved, so the environment is read at every start: %v", err))
		}
		return c, notes, nil
	}
	for _, name := range environment {
		v := os.Getenv(name)
		if v == "" {
			continue
		}
		have := map[string]string{"VIY_SERVER": c.Server, "VIY_TOKEN": c.Token, "VIY_FINGERPRINT": c.Fingerprint,
			"VIY_DOCKER": strconv.FormatBool(c.Docker.Enabled)}[name]
		if v != have {
			notes = append(notes, fmt.Sprintf("%s differs from %s; the file wins. Delete the file to start over from the environment.", name, path))
		}
	}
	return c, notes, nil
}

// Marshal is the file Save writes.
func Marshal(c Config) ([]byte, error) {
	data, err := yaml.Marshal(c)
	return append([]byte("# Written by the Viy agent; comments are not kept.\n"), data...), err
}

// Save replaces the file at once, so a crash cannot leave half of it.
func Save(c Config) error {
	data, err := Marshal(c)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(c.Path), ".agent-*") // readable by its owner only: it holds the token
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // gone already after a successful rename
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), c.Path)
}
