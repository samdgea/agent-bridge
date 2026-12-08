// Package agy implements the delegate_agy backend: one short-lived
// `agy acp` process per delegation, driven through the ACP client
// ported from agy-cli-wrapper.
package agy

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/samdgea/agent-bridge/internal/acp"
)

// Request is one delegate_agy call.
type Request struct {
	Prompt  string
	Model   string // codename (neon|carbon|hydrogen) or full modelId
	CWD     string
	Timeout time.Duration
	// MCPServers are allowlist-resolved MCP server definitions handed
	// to the agent in session/new. Resolution from names happens in
	// the caller (internal/config); Delegate only forwards them.
	MCPServers []acp.MCPServer
}

// Result is the outcome of a completed delegation.
type Result struct {
	Text       string
	Model      string // model as requested
	ModelID    string // modelId actually sent to session/set_model
	StopReason string
	Duration   time.Duration
}

// Delegate runs one prompt turn against `agy acp` in req.CWD.
//
// The caller is responsible for the cost-guardrail check; Delegate
// assumes the model has already been cleared. The agy process is
// spawned with --sandbox by the ACP client, and every permission
// request it sends is rejected (same policy as agy-cli-wrapper).
func Delegate(ctx context.Context, bin string, req Request) (*Result, error) {
	start := time.Now()
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}
	modelID := acp.ResolveModelID(ctx, bin, req.Model, nil)

	client := acp.New(bin, req.CWD, nil)
	defer client.Close()
	if err := client.Start(ctx); err != nil {
		return nil, err
	}
	sid, err := client.NewSession(ctx, req.MCPServers)
	if err != nil {
		return nil, fmt.Errorf("acp session/new: %w", err)
	}
	defer client.CloseSession(context.Background(), sid)
	if modelID != "" {
		if err := client.SetModel(ctx, sid, modelID); err != nil {
			return nil, fmt.Errorf("acp session/set_model %q: %w", modelID, err)
		}
	}
	var sb strings.Builder
	stats, err := client.Prompt(ctx, sid, []acp.ContentBlock{acp.TextBlock(req.Prompt)}, func(chunk string) {
		sb.WriteString(chunk)
	})
	res := &Result{
		Model:    req.Model,
		ModelID:  modelID,
		Duration: time.Since(start),
	}
	if stats != nil {
		res.StopReason = stats.StopReason
	}
	res.Text = sb.String()
	if err != nil {
		if res.Text != "" {
			return res, fmt.Errorf("agy turn failed after partial output: %w", err)
		}
		return nil, err
	}
	return res, nil
}
