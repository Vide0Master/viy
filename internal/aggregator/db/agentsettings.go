package db

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/Vide0Master/viy/internal/pki"
	"github.com/Vide0Master/viy/internal/wire"
)

const maxExcluded = 100

// AgentSettings is what the administrator dictates to one agent.
type AgentSettings struct {
	Server        string   `json:"server"`
	Fingerprint   string   `json:"fingerprint"` // "" trusts public certificates
	Interval      int      `json:"interval"`    // seconds between metrics
	Host          bool     `json:"host"`
	Checks        bool     `json:"checks"`
	Docker        bool     `json:"docker"`
	DockerExclude []string `json:"dockerExclude"`
}

func (s *AgentSettings) check() error {
	s.Server, s.Fingerprint = strings.TrimSpace(s.Server), strings.TrimSpace(s.Fingerprint)
	if !hostPort(s.Server) {
		return Invalid{"server"}
	}
	if _, err := pki.ClientConfig(s.Fingerprint); err != nil {
		return Invalid{"fingerprint"}
	}
	if s.Interval < 1 || s.Interval > 3600 {
		return Invalid{"interval"}
	}
	excluded := []string{}
	for _, name := range s.DockerExclude {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		if !wire.ContainerName.MatchString(name) {
			return Invalid{"dockerExclude"}
		}
		excluded = append(excluded, name)
	}
	if s.DockerExclude = slices.Compact(excluded); len(s.DockerExclude) > maxExcluded {
		return Invalid{"dockerExclude"}
	}
	return nil
}

// SaveAgentSettings stores s, normalised, for an existing agent.
func (d *DB) SaveAgentSettings(ctx context.Context, agent string, s *AgentSettings) error {
	if err := s.check(); err != nil {
		return err
	}
	value, err := toJSON(s)
	if err != nil {
		return err
	}
	return affected(d.SQL.ExecContext(ctx, `INSERT INTO agent_settings (agent, value) SELECT name, ? FROM agents WHERE name = ? COLLATE BINARY
		ON CONFLICT(agent) DO UPDATE SET value = excluded.value`, value, agent))
}

// AgentSettings returns what was set for an agent; nil is nothing.
func (d *DB) AgentSettings(ctx context.Context, agent string) (*AgentSettings, error) {
	var value string
	err := d.SQL.QueryRowContext(ctx, `SELECT value FROM agent_settings WHERE agent = ? COLLATE BINARY`, agent).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s := &AgentSettings{}
	return s, fromJSON(value, s)
}

// DeleteAgentSettings stops dictating; the agent keeps what its file holds.
func (d *DB) DeleteAgentSettings(ctx context.Context, agent string) error {
	_, err := d.SQL.ExecContext(ctx, `DELETE FROM agent_settings WHERE agent = ? COLLATE BINARY`, agent)
	return err
}
