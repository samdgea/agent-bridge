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

// TestParseStreamV3Fixture parses a fixture built from a REAL
// kiro-cli 3.9.0 engine-v3 stream captured live on 2026-12-09
// (run with --agent bulk-coder). The config_option_update line's
// configOptions array was shrunk to one entry; everything else,
// including runFinished's finalText, is verbatim.
func TestParseStreamV3Fixture(t *testing.T) {
	f, err := os.Open("testdata/stream_v3.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	p := ParseStream(f)
	if p.SessionID != "sess_b8a32c31-8bb3-4924-ae13-7ac1239858f3" {
		t.Errorf("SessionID = %q, want the capture's sess_ id", p.SessionID)
	}
	wantFinal := "Saya tidak bisa menampilkan daftar file Go di `/Users/abdi/agent-bridge`. Perintah `find` untuk mencarinya ditolak oleh sesi non-interaktif ini. Karena itu saya belum membaca isi folder dan tidak akan menebak nama file atau fungsinya.\n\nAda dua cara untuk melanjutkan:\n- Izinkan eksekusi perintah baca-saja seperti `find . -name '*.go'` dan `wc -l`, lalu minta saya mengulang.\n- Kirim daftar file atau isinya ke sini. Saya akan menjelaskan fungsi masing-masing secara singkat.\n\nSaya belum mengubah apa pun di workspace."
	if p.FinalText != wantFinal {
		t.Errorf("FinalText mismatch:\n got %q\nwant %q", p.FinalText, wantFinal)
	}
	if p.RunStatus != "success" {
		t.Errorf("RunStatus = %q, want success", p.RunStatus)
	}
	// The fixture keeps every agent_message_chunk line of the real
	// run, so the concatenation equals the final answer — and it
	// must contain ONLY message text: the thought chunks in the
	// fixture ("I'm checking the memory note...") must not leak in.
	if p.Text != wantFinal {
		t.Errorf("Text = %q, want chunk concatenation == finalText", p.Text)
	}
	if strings.Contains(p.Text, "checking the memory") {
		t.Errorf("thought chunk text leaked into Text: %q", p.Text)
	}
	if len(p.ToolCalls) == 0 || p.ToolCalls[0] != "Daftar file Go di workspace" {
		t.Errorf("ToolCalls = %v, want first entry to record the tool_call sighting", p.ToolCalls)
	}
	if p.Events == 0 || p.Events != p.RawLines {
		t.Errorf("Events = %d, RawLines = %d, want all fixture lines decoded", p.Events, p.RawLines)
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
