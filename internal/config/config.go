// Package config loads agent-bridge's bridge-level configuration
// file. Today the file carries exactly one thing: the allowlist of
// MCP servers that delegate_agy may forward to an agy worker over
// ACP (session/new mcpServers).
//
// The allowlist is a security boundary: the orchestrator can only
// ever ask for servers BY NAME, and the bridge resolves names to
// definitions the owner wrote in this file. An unknown name is an
// error before anything is spawned, so a prompt can never inject an
// arbitrary MCP server (command) into a worker session.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/samdgea/agent-bridge/internal/acp"
)

// ServerDef is one allowlisted MCP server definition as written by
// the owner in the config file.
type ServerDef struct {
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
}

// Config is the parsed config file.
type Config struct {
	MCPServers map[string]ServerDef `json:"mcpServers"`

	// Path is the file the config was loaded from ("" when no file
	// was found and defaults are in effect).
	Path string `json:"-"`
}

// Path resolves the config file location: $AGENT_BRIDGE_CONFIG, or
// ~/.config/agent-bridge/config.json by default.
func Path() string {
	if v := os.Getenv("AGENT_BRIDGE_CONFIG"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "agent-bridge", "config.json")
}

// Load reads and parses the config file. A missing file is not an
// error: it yields an empty allowlist, which is exactly the v0.1
// behavior (no MCP servers are ever forwarded).
func Load() (*Config, error) {
	cfg := &Config{MCPServers: map[string]ServerDef{}}
	p := Path()
	if p == "" {
		return cfg, nil
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", p, err)
	}
	if cfg.MCPServers == nil {
		cfg.MCPServers = map[string]ServerDef{}
	}
	cfg.Path = p
	return cfg, nil
}

// LoadEmpty returns a Config with an empty allowlist, used when the
// real config fails to load (fail closed).
func LoadEmpty() (*Config, error) {
	return &Config{MCPServers: map[string]ServerDef{}}, nil
}

// Names returns the allowlisted server names, sorted.
func (c *Config) Names() []string {
	names := make([]string, 0, len(c.MCPServers))
	for n := range c.MCPServers {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Resolve converts allowlisted names to ACP server definitions for
// session/new. Any unknown name is an error; nothing is spawned by
// this package, and callers must resolve before spawning.
func (c *Config) Resolve(names []string) ([]acp.MCPServer, error) {
	out := make([]acp.MCPServer, 0, len(names))
	for _, name := range names {
		def, ok := c.MCPServers[name]
		if !ok {
			return nil, fmt.Errorf("mcp server %q is not in the agent-bridge allowlist (%s); only servers the owner registered there can be forwarded to a worker", name, c.source())
		}
		args := def.Args
		if args == nil {
			args = []string{}
		}
		out = append(out, acp.MCPServer{
			Name:    name,
			Command: def.Command,
			Args:    args,
			Env:     EnvArray(def.Env),
		})
	}
	return out, nil
}

func (c *Config) source() string {
	if c.Path != "" {
		return c.Path
	}
	return "no config file found"
}

// EnvArray converts an env map to the ACP [{name, value}] array
// shape, sorted by name so the output is deterministic.
func EnvArray(env map[string]string) []acp.EnvVar {
	out := make([]acp.EnvVar, 0, len(env))
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, acp.EnvVar{Name: k, Value: env[k]})
	}
	return out
}
