// Package mcp is a minimal Model Context Protocol server speaking
// JSON-RPC 2.0 over stdio (newline-delimited), implemented with the Go
// standard library only.
//
// It supports the subset of MCP an orchestrator needs from
// agent-bridge: initialize, ping, tools/list, tools/call, and —
// when a prompt provider is attached — prompts/list and
// prompts/get. Diagnostics go to stderr; stdout carries protocol
// messages only.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
)

// ProtocolVersion is the MCP revision this server answers with when
// the client does not propose one it accepts.
const ProtocolVersion = "2024-11-05"

// ToolDef is the tools/list entry for one tool.
type ToolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// CallResult is what a tool handler returns.
type CallResult struct {
	Text    string
	IsError bool
}

// Handler executes one tool call with raw JSON arguments.
type Handler func(ctx context.Context, args json.RawMessage) CallResult

// Tool binds a definition to its handler.
type Tool struct {
	Def     ToolDef
	Handler Handler
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// PromptDef is the prompts/list entry for one prompt.
type PromptDef struct {
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	Arguments   []PromptArg `json:"arguments,omitempty"`
}

// PromptArg describes one argument a prompt accepts.
type PromptArg struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required"`
}

// PromptMessage is one message of a prompts/get result.
type PromptMessage struct {
	Role    string      `json:"role"`
	Content contentItem `json:"content"`
}

// PromptResult is the prompts/get result.
type PromptResult struct {
	Description string          `json:"description,omitempty"`
	Messages    []PromptMessage `json:"messages"`
}

// PromptProvider supplies prompts/list and prompts/get. When a
// Server has one, it advertises the prompts capability.
type PromptProvider interface {
	ListPrompts() []PromptDef
	GetPrompt(name string, args map[string]string) (PromptResult, error)
}

// Server is an MCP stdio server. Construct with New, run with Serve.
type Server struct {
	name    string
	version string
	tools   []Tool
	byName  map[string]*Tool
	prompts PromptProvider

	outMu sync.Mutex
	out   *bufio.Writer
	wg    sync.WaitGroup
}

// New builds a Server exposing the given tools, in list order.
func New(name, version string, tools []Tool) *Server {
	s := &Server{name: name, version: version, byName: make(map[string]*Tool)}
	for i := range tools {
		s.tools = append(s.tools, tools[i])
		s.byName[tools[i].Def.Name] = &s.tools[len(s.tools)-1]
	}
	return s
}

// SetPrompts attaches a prompt provider; the server then advertises
// the prompts capability and answers prompts/list and prompts/get.
func (s *Server) SetPrompts(p PromptProvider) { s.prompts = p }

// Serve reads newline-delimited JSON-RPC from in until EOF, handling
// requests concurrently, and waits for in-flight calls to finish
// before returning.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	s.out = bufio.NewWriter(out)
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			s.write(rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}})
			continue
		}
		if req.ID == nil || string(req.ID) == "null" {
			// Notification: nothing to answer (initialized, cancelled, ...).
			continue
		}
		s.wg.Add(1)
		go func(req rpcRequest) {
			defer s.wg.Done()
			s.write(s.handle(ctx, &req))
		}(req)
	}
	if err := sc.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "agent-bridge: stdin read error: %v\n", err)
	}
	s.wg.Wait()
	return nil
}

func (s *Server) write(resp rpcResponse) {
	b, err := json.Marshal(resp)
	if err != nil {
		return
	}
	s.outMu.Lock()
	defer s.outMu.Unlock()
	_, _ = s.out.Write(append(b, '\n'))
	_ = s.out.Flush()
}

func (s *Server) handle(ctx context.Context, req *rpcRequest) rpcResponse {
	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		version := p.ProtocolVersion
		if version == "" {
			version = ProtocolVersion
		}
		caps := map[string]any{"tools": map[string]any{}}
		if s.prompts != nil {
			caps["prompts"] = map[string]any{}
		}
		resp.Result = map[string]any{
			"protocolVersion": version,
			"capabilities":    caps,
			"serverInfo":      map[string]any{"name": s.name, "version": s.version},
		}
	case "ping":
		resp.Result = map[string]any{}
	case "prompts/list":
		if s.prompts == nil {
			resp.Error = &rpcError{Code: -32601, Message: "prompts not supported"}
			break
		}
		resp.Result = map[string]any{"prompts": s.prompts.ListPrompts()}
	case "prompts/get":
		if s.prompts == nil {
			resp.Error = &rpcError{Code: -32601, Message: "prompts not supported"}
			break
		}
		var p struct {
			Name      string            `json:"name"`
			Arguments map[string]string `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.Name == "" {
			resp.Error = &rpcError{Code: -32602, Message: "prompts/get requires a prompt name"}
			break
		}
		result, err := s.prompts.GetPrompt(p.Name, p.Arguments)
		if err != nil {
			resp.Error = &rpcError{Code: -32602, Message: err.Error()}
			break
		}
		resp.Result = result
	case "tools/list":
		defs := make([]ToolDef, 0, len(s.tools))
		for _, t := range s.tools {
			defs = append(defs, t.Def)
		}
		resp.Result = map[string]any{"tools": defs}
	case "tools/call":
		resp.Result = s.call(ctx, req.Params)
	default:
		resp.Error = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}
	return resp
}

type callParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type callResultWire struct {
	Content []contentItem `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

type contentItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// TextContent builds a text content item (used by prompt providers
// in other packages, which cannot name contentItem directly).
func TextContent(text string) contentItem {
	return contentItem{Type: "text", Text: text}
}

func (s *Server) call(ctx context.Context, raw json.RawMessage) callResultWire {
	var p callParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return errResult("invalid tools/call params: " + err.Error())
	}
	tool, ok := s.byName[p.Name]
	if !ok {
		return errResult("unknown tool: " + p.Name)
	}
	args := p.Arguments
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	res := tool.Handler(ctx, args)
	return callResultWire{
		Content: []contentItem{{Type: "text", Text: res.Text}},
		IsError: res.IsError,
	}
}

func errResult(msg string) callResultWire {
	return callResultWire{Content: []contentItem{{Type: "text", Text: msg}}, IsError: true}
}
