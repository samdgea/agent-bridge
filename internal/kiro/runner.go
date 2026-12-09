package kiro

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// DefaultTrustTools is the restricted tool set granted to kiro worker
// sessions when the caller does not ask for shell access: read/write
// files and search code, nothing else.
const DefaultTrustTools = "fs_read,fs_write,grep,glob,code"

// ShellToolName is the kiro (V2) tool name added to the trust set when
// a delegation explicitly allows shell execution. It is a named
// constant so it can be adjusted in one place if kiro renames it; it
// can also be overridden at runtime with the AGENT_BRIDGE_KIRO_SHELL_TOOL
// environment variable.
const ShellToolName = "execute_bash"

func shellToolName() string {
	if v := os.Getenv("AGENT_BRIDGE_KIRO_SHELL_TOOL"); v != "" {
		return v
	}
	return ShellToolName
}

// TrustTools builds the --trust-tools value for a run.
func TrustTools(allowShell bool) string {
	if !allowShell {
		return DefaultTrustTools
	}
	return DefaultTrustTools + "," + shellToolName()
}

// Request is one delegate_kiro / kiro_continue call.
type Request struct {
	Prompt     string
	Model      string
	CWD        string
	Effort     string // optional: low|medium|high|xhigh|max
	Agent      string // optional: kiro agent profile name (--agent)
	AllowShell bool
	ResumeID   string // optional: continue an existing session
	Timeout    time.Duration
}

// Result is the outcome of a completed kiro run.
type Result struct {
	Text      string
	SessionID string
	Model     string
	ToolCalls []string
	Duration  time.Duration
	// RawFallback is true when no agent text could be parsed from the
	// stream and Text holds raw stdout instead.
	RawFallback bool
}

// Run spawns kiro-cli headless in req.CWD and parses its stream-json
// output. The caller is responsible for the cost-guardrail check;
// Run assumes the model has already been cleared.
func Run(ctx context.Context, bin string, req Request) (*Result, error) {
	start := time.Now()
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}
	args := []string{
		"chat",
		"--no-interactive",
		"--output-format", "stream-json",
		"--trust-tools", TrustTools(req.AllowShell),
	}
	// --model is only passed when the caller chose one: with an
	// agent profile and no explicit model, the profile's own pinned
	// model must win, and kiro-cli only honors it when the flag is
	// absent entirely.
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if req.Effort != "" {
		args = append(args, "--effort", req.Effort)
	}
	if req.Agent != "" {
		args = append(args, "--agent", req.Agent)
	}
	if req.ResumeID != "" {
		args = append(args, "--resume-id", req.ResumeID)
	}
	args = append(args, req.Prompt)

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = req.CWD
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()

	parsed := ParseStream(bytes.NewReader(stdout.Bytes()))
	res := &Result{
		Model:     req.Model,
		SessionID: parsed.SessionID,
		ToolCalls: parsed.ToolCalls,
		Duration:  time.Since(start),
	}
	if parsed.FinalText != "" {
		// runFinished finalText is the authoritative complete answer.
		res.Text = parsed.FinalText
	} else if parsed.Text != "" {
		res.Text = parsed.Text
	} else if stdout.Len() > 0 {
		res.Text = truncate(stdout.String(), 8000)
		res.RawFallback = true
	}
	if runErr != nil {
		detail := strings.TrimSpace(stderr.String())
		if len(detail) > 1000 {
			detail = detail[len(detail)-1000:]
		}
		if res.Text == "" {
			return nil, fmt.Errorf("kiro-cli failed: %w (stderr: %s)", runErr, detail)
		}
		return res, fmt.Errorf("kiro-cli exited with error after producing output: %w (stderr: %s)", runErr, detail)
	}
	if res.Text == "" {
		return nil, fmt.Errorf("kiro-cli produced no output (stderr: %s)", strings.TrimSpace(stderr.String()))
	}
	return res, nil
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "\n... [truncated]"
}

// ModelLister runs `kiro-cli chat --list-models --format json` and
// caches the result in memory for the life of the process.
type ModelLister struct {
	Bin string

	mu     sync.Mutex
	cached json.RawMessage
}

// List returns the raw JSON of the model list, fetching it on first
// use and serving the cache afterwards.
func (m *ModelLister) List(ctx context.Context) (json.RawMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cached != nil {
		return m.cached, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.Bin, "chat", "--list-models", "--format", "json")
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("kiro-cli chat --list-models: %w", err)
	}
	trimmed := bytes.TrimSpace(out)
	if !json.Valid(trimmed) {
		return nil, fmt.Errorf("kiro-cli chat --list-models returned invalid JSON: %.200s", string(trimmed))
	}
	m.cached = json.RawMessage(append([]byte(nil), trimmed...))
	return m.cached, nil
}
