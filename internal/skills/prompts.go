package skills

import (
	"fmt"
	"strings"

	"github.com/samdgea/agent-bridge/internal/mcp"
)

// PromptProvider adapts a Store to mcp.PromptProvider, serving the
// loaded skills as MCP prompts.
type PromptProvider struct {
	Store *Store
}

// ListPrompts implements mcp.PromptProvider.
func (p PromptProvider) ListPrompts() []mcp.PromptDef {
	defs := []mcp.PromptDef{}
	for _, sk := range p.Store.List() {
		def := mcp.PromptDef{Name: sk.Name, Description: sk.Description}
		for _, arg := range sk.Arguments() {
			def.Arguments = append(def.Arguments, mcp.PromptArg{Name: arg})
		}
		defs = append(defs, def)
	}
	return defs
}

// GetPrompt implements mcp.PromptProvider: one user message holding
// the skill's instruction text with {{placeholders}} substituted
// from args. When the skill's frontmatter suggests a pool/model, a
// short advisory header line is prepended so the orchestrator can
// route the delegation accordingly.
func (p PromptProvider) GetPrompt(name string, args map[string]string) (mcp.PromptResult, error) {
	sk, ok := p.Store.Get(name)
	if !ok {
		return mcp.PromptResult{}, fmt.Errorf("unknown prompt: %s", name)
	}
	text := Render(sk.Body, args)
	if sk.Pool != "" || sk.Model != "" {
		var hints []string
		if sk.Pool != "" {
			hints = append(hints, "pool: "+sk.Pool)
		}
		if sk.Model != "" {
			hints = append(hints, "model: "+sk.Model)
		}
		text = fmt.Sprintf("[skill %s — suggested %s]\n%s", sk.Name, strings.Join(hints, ", "), text)
	}
	return mcp.PromptResult{
		Description: sk.Description,
		Messages: []mcp.PromptMessage{
			{Role: "user", Content: mcp.TextContent(text)},
		},
	}, nil
}
