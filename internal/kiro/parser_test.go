package kiro

import (
	"os"
	"strings"
	"testing"
)

func TestParseStreamFixture(t *testing.T) {
	f, err := os.Open("testdata/stream_fixture.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	p := ParseStream(f)
	if p.Text != "Halo, ini jawaban stub kiro." {
		t.Errorf("Text = %q, want concatenated agent chunks", p.Text)
	}
	if p.SessionID != "sess-stub-123" {
		t.Errorf("SessionID = %q, want sess-stub-123", p.SessionID)
	}
	if len(p.ToolCalls) != 1 {
		t.Errorf("ToolCalls = %v, want 1 entry", p.ToolCalls)
	}
	if p.Events != 6 {
		t.Errorf("Events = %d, want 6 decodable lines", p.Events)
	}
}

func TestParseStreamBareShapes(t *testing.T) {
	in := strings.Join([]string{
		`{"sessionId":"s1","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"A"}}}`,
		`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"B"}}`,
		`not json at all`,
		`{"jsonrpc":"2.0","method":"session/update","params":{"session_id":"s2","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"C"}}}}`,
	}, "\n")
	p := ParseStream(strings.NewReader(in))
	if p.Text != "ABC" {
		t.Errorf("Text = %q, want ABC", p.Text)
	}
	if p.SessionID != "s1" {
		t.Errorf("SessionID = %q, want s1 (first seen wins)", p.SessionID)
	}
}

func TestTrustTools(t *testing.T) {
	if got := TrustTools(false); got != DefaultTrustTools {
		t.Errorf("TrustTools(false) = %q", got)
	}
	got := TrustTools(true)
	if !strings.HasSuffix(got, ","+ShellToolName) {
		t.Errorf("TrustTools(true) = %q, want suffix ,%s", got, ShellToolName)
	}
}
