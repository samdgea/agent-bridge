// Package logx appends one JSON line per delegation to
// <stateDir>/delegations.jsonl, so the owner can audit what the
// orchestrator delegated, to which pool and model, and what it cost in
// time. Prompt contents are never logged in full: only a short preview.
package logx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// PreviewLen is the maximum number of prompt characters recorded.
const PreviewLen = 120

// Entry is one delegation record.
type Entry struct {
	Time       time.Time `json:"ts"`
	Tool       string    `json:"tool"`
	Pool       string    `json:"pool"` // "agy" | "kiro"
	Model      string    `json:"model"`
	CWD        string    `json:"cwd,omitempty"`
	Status     string    `json:"status"` // "ok" | "rejected" | "error"
	DurationMS int64     `json:"duration_ms"`
	Prompt     string    `json:"prompt_preview,omitempty"`
	Error      string    `json:"error,omitempty"`
	// Agent is the kiro agent profile used, when any.
	Agent string `json:"agent,omitempty"`
	// MCPServers lists the NAMES of allowlisted MCP servers forwarded
	// to an agy worker. Names only — never their definitions or env
	// values, which may carry secrets.
	MCPServers []string `json:"mcp_servers,omitempty"`
	// Expensive records that the call deliberately unlocked a
	// last-resort expensive model via allow_expensive=true (agy Opus
	// or kiro gpt-5.6-sol), so such usage is auditable.
	Expensive bool `json:"expensive,omitempty"`
}

// Logger appends entries to delegations.jsonl in a state directory.
// A nil Logger is valid and discards entries.
type Logger struct {
	mu   sync.Mutex
	path string
}

// StateDir resolves the state directory: $AGENT_BRIDGE_STATE_DIR, or
// ~/.local/share/agent-bridge by default.
func StateDir() string {
	if v := os.Getenv("AGENT_BRIDGE_STATE_DIR"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".agent-bridge"
	}
	return filepath.Join(home, ".local", "share", "agent-bridge")
}

// New creates a Logger writing into dir (created on first use). If dir
// cannot be created, logging is silently disabled and nil is returned:
// auditing must never break delegation.
func New(dir string) *Logger {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil
	}
	return &Logger{path: filepath.Join(dir, "delegations.jsonl")}
}

// Preview truncates a prompt to PreviewLen characters for logging.
func Preview(prompt string) string {
	r := []rune(prompt)
	if len(r) > PreviewLen {
		return string(r[:PreviewLen])
	}
	return prompt
}

// Log appends one entry. Errors are ignored by design.
func (l *Logger) Log(e Entry) {
	if l == nil {
		return
	}
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(b, '\n'))
}
