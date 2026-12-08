package mcp

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
)

type fakePrompts struct{}

func (fakePrompts) ListPrompts() []PromptDef {
	return []PromptDef{{Name: "demo", Description: "demo prompt", Arguments: []PromptArg{{Name: "who"}}}}
}

func (fakePrompts) GetPrompt(name string, args map[string]string) (PromptResult, error) {
	if name != "demo" {
		return PromptResult{}, fmt.Errorf("unknown prompt: %s", name)
	}
	return PromptResult{
		Description: "demo prompt",
		Messages:    []PromptMessage{{Role: "user", Content: TextContent("hello " + args["who"])}},
	}, nil
}

func serve(t *testing.T, s *Server, input string) string {
	t.Helper()
	var out bytes.Buffer
	if err := s.Serve(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	return out.String()
}

func TestPromptsAdvertisedAndServed(t *testing.T) {
	s := New("agent-bridge", "test", nil)
	s.SetPrompts(fakePrompts{})
	out := serve(t, s, strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"prompts/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"prompts/get","params":{"name":"demo","arguments":{"who":"world"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"prompts/get","params":{"name":"nope"}}`,
		"",
	}, "\n"))
	if !strings.Contains(out, `"prompts":{}`) {
		t.Errorf("initialize did not advertise prompts capability:\n%s", out)
	}
	if !strings.Contains(out, `"name":"demo"`) {
		t.Errorf("prompts/list missing demo:\n%s", out)
	}
	if !strings.Contains(out, `hello world`) {
		t.Errorf("prompts/get did not render arguments:\n%s", out)
	}
	if !strings.Contains(out, `unknown prompt: nope`) {
		t.Errorf("prompts/get of unknown name did not error:\n%s", out)
	}
}

func TestPromptsNotAdvertisedWithoutProvider(t *testing.T) {
	s := New("agent-bridge", "test", nil)
	out := serve(t, s, strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"prompts/list"}`,
		"",
	}, "\n"))
	if strings.Contains(out, `"prompts":{}`) {
		t.Errorf("prompts capability advertised without a provider:\n%s", out)
	}
	if !strings.Contains(out, `prompts not supported`) {
		t.Errorf("prompts/list without provider should error:\n%s", out)
	}
}
