// Package kiro implements the delegate_kiro backend: it spawns
// `kiro-cli chat` headless with --output-format stream-json and parses
// the resulting JSON Lines stream.
//
// The parser is deliberately DEFENSIVE. The exact stream-json schema
// of kiro-cli 3.9.0 has not been observed directly; the help text says
// the stream carries "the run's ACP events as JSON Lines", so the
// parser understands ACP session/update notifications in the shapes
// they plausibly arrive in, and degrades to raw stdout when nothing
// parses.
package kiro

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
)

// Parsed is the accumulated result of parsing a kiro stream.
type Parsed struct {
	Text      string   // concatenated agent message text
	SessionID string   // first session id seen, if any
	ToolCalls []string // names/kinds of tool_call updates seen
	Events    int      // JSON lines successfully decoded
	RawLines  int      // total lines read
}

// contentBlock mirrors the ACP content block shape.
type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// updateBody mirrors the "update" object of a session/update.
type updateBody struct {
	SessionUpdate string        `json:"sessionUpdate"`
	Content       *contentBlock `json:"content"`
	ToolCallID    string        `json:"toolCallId"`
	Title         string        `json:"title"`
	Kind          string        `json:"kind"`
}

// wireEvent covers the plausible envelopes of one stream-json line:
//
//	{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":..,"update":{..}}}
//	{"method":"session/update","params":{...}}
//	{"sessionId":..,"update":{...}}            (bare params)
//	{"sessionUpdate":"agent_message_chunk",...} (bare update)
type wireEvent struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`

	// Bare-params shape.
	SessionID string      `json:"sessionId"`
	AltSID    string      `json:"session_id"`
	Update    *updateBody `json:"update"`

	// Bare-update shape.
	SessionUpdate string        `json:"sessionUpdate"`
	Content       *contentBlock `json:"content"`
}

type paramsBody struct {
	SessionID string      `json:"sessionId"`
	AltSID    string      `json:"session_id"`
	Update    *updateBody `json:"update"`
}

// ParseStream reads JSON Lines from r and accumulates agent text,
// session id and tool-call sightings. Undecodable lines are counted
// but otherwise ignored.
func ParseStream(r io.Reader) *Parsed {
	p := &Parsed{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		p.RawLines++
		var ev wireEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue
		}
		p.Events++
		p.absorb(&ev)
	}
	return p
}

func (p *Parsed) absorb(ev *wireEvent) {
	// Envelope with params: unwrap one level.
	if len(ev.Params) > 0 {
		var pb paramsBody
		if err := json.Unmarshal(ev.Params, &pb); err == nil {
			p.noteSession(pb.SessionID, pb.AltSID)
			if pb.Update != nil {
				p.absorbUpdate(pb.Update)
			}
			return
		}
	}
	p.noteSession(ev.SessionID, ev.AltSID)
	if ev.Update != nil {
		p.absorbUpdate(ev.Update)
		return
	}
	// Bare update object.
	if ev.SessionUpdate != "" {
		p.absorbUpdate(&updateBody{SessionUpdate: ev.SessionUpdate, Content: ev.Content})
	}
}

func (p *Parsed) noteSession(ids ...string) {
	if p.SessionID != "" {
		return
	}
	for _, id := range ids {
		if id != "" {
			p.SessionID = id
			return
		}
	}
}

func (p *Parsed) absorbUpdate(u *updateBody) {
	switch u.SessionUpdate {
	case "agent_message_chunk":
		if u.Content != nil && u.Content.Type == "text" {
			p.Text += u.Content.Text
		}
	case "tool_call", "tool_call_update":
		name := u.Title
		if name == "" {
			name = u.Kind
		}
		if name == "" {
			name = u.SessionUpdate
		}
		p.ToolCalls = append(p.ToolCalls, name)
	}
}
