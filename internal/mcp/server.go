// Package mcp is a minimal Model Context Protocol server speaking
// JSON-RPC 2.0 over stdio (newline-delimited), implemented with the Go
// standard library only.
//
// It supports the subset of MCP an orchestrator needs from
// agent-bridge: initialize, ping, tools/list and tools/call.
// Diagnostics go to stderr; stdout carries protocol messages only.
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

// Server is an MCP stdio server. Construct with New, run with Serve.
type Server struct {
	name    string
	version string
	tools   []Tool
	byName  map[string]*Tool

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
		resp.Result = map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": s.name, "version": s.version},
		}
	case "ping":
		resp.Result = map[string]any{}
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
