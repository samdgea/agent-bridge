// Package kiro implements the delegate_kiro backend: it spawns
// `kiro-cli chat` headless with --output-format stream-json and parses
// the resulting JSON Lines stream.
//
// The parser is deliberately DEFENSIVE. The stream-json schema of
// kiro-cli 3.9.0 was observed live on 2026-12-09: when a run uses the
// engine-v3 path (e.g. under an agent profile), every line is an
// envelope {"type": ..., "data": {...}} whose sessionUpdate entries
// carry ACP session/update payloads, and the run ends with a
// runFinished event whose data.finalText is the authoritative final
// answer. The parser understands that envelope plus the ACP shapes
// it plausibly arrives in without it, and degrades to raw stdout
// when nothing parses.
package kiro

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
)

// Parsed is the accumulated result of parsing a kiro stream.
type Parsed struct {
	Text      string   // concatenated agent message text (agent_message_chunk only)
	SessionID string   // first session id seen, if any
	ToolCalls []string // names/kinds of tool_call updates seen
	Events    int      // JSON lines successfully decoded
	RawLines  int      // total lines read
	// FinalText is the runFinished event's finalText (engine-v3
	// envelope): the authoritative complete final answer, preferred
	// over the chunk-concatenated Text when present.
	FinalText string
	// RunStatus is the runFinished event's status (e.g. "success").
	RunStatus string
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

// wireEvent covers the envelopes of one stream-json line:
//
//	{"type":"sessionUpdate","data":{"sessionId":..,"update":{..}}}  (engine v3, observed live)
//	{"type":"runFinished","data":{"sessionId":..,"status":"success","finalText":..}}
//	{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":..,"update":{..}}}
//	{"method":"session/update","params":{...}}
//	{"sessionId":..,"update":{...}}            (bare params)
//	{"sessionUpdate":"agent_message_chunk",...} (bare update)
type wireEvent struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`

	// Engine-v3 envelope shape.
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`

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

// dataBody mirrors the "data" object of an engine-v3 envelope line.
type dataBody struct {
	SessionID string      `json:"sessionId"`
	AltSID    string      `json:"session_id"`
	Update    *updateBody `json:"update"`
	FinalText string      `json:"finalText"`
	Status    string      `json:"status"`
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
	// Engine-v3 envelope: {"type": ..., "data": {...}}.
	if len(ev.Data) > 0 {
		var db dataBody
		if err := json.Unmarshal(ev.Data, &db); err == nil {
			p.noteSession(db.SessionID, db.AltSID)
			if db.Update != nil {
				p.absorbUpdate(db.Update)
			}
			if ev.Type == "runFinished" {
				if db.FinalText != "" {
					p.FinalText = db.FinalText
				}
				if db.Status != "" {
					p.RunStatus = db.Status
				}
			}
			return
		}
	}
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
