package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadSampleStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "code-review.md"), []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestPromptProviderList(t *testing.T) {
	p := PromptProvider{Store: loadSampleStore(t)}
	defs := p.ListPrompts()
	if len(defs) != 1 {
		t.Fatalf("defs = %v", defs)
	}
	if defs[0].Name != "code-review" || defs[0].Description == "" {
		t.Errorf("def = %+v", defs[0])
	}
	if len(defs[0].Arguments) != 1 || defs[0].Arguments[0].Name != "target" {
		t.Errorf("arguments = %+v", defs[0].Arguments)
	}
}

func TestPromptProviderGet(t *testing.T) {
	p := PromptProvider{Store: loadSampleStore(t)}
	res, err := p.GetPrompt("code-review", map[string]string{"target": "internal/acp"})
	if err != nil {
		t.Fatalf("GetPrompt: %v", err)
	}
	if len(res.Messages) != 1 || res.Messages[0].Role != "user" {
		t.Fatalf("messages = %+v", res.Messages)
	}
	text := res.Messages[0].Content.Text
	if strings.Contains(text, "name: code-review") || strings.Contains(text, "---") {
		t.Errorf("frontmatter leaked into prompt text: %q", text)
	}
	if !strings.Contains(text, "Review internal/acp carefully.") {
		t.Errorf("placeholder not substituted: %q", text)
	}
	if !strings.Contains(text, "suggested pool: kiro, model: claude-sonnet-5.5") {
		t.Errorf("advisory header missing: %q", text)
	}
	if _, err := p.GetPrompt("nope", nil); err == nil {
		t.Error("GetPrompt of unknown skill must fail")
	}
}
