package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `---
name: code-review
description: Review kode fokus bug & keamanan
pool: kiro
model: claude-sonnet-5.5
---
Review {{target}} carefully.
Focus on correctness.
`

func TestParseFrontmatter(t *testing.T) {
	s := Parse(sample, "fallback")
	if s.Name != "code-review" {
		t.Errorf("Name = %q", s.Name)
	}
	if s.Description != "Review kode fokus bug & keamanan" {
		t.Errorf("Description = %q", s.Description)
	}
	if s.Pool != "kiro" || s.Model != "claude-sonnet-5.5" {
		t.Errorf("Pool/Model = %q/%q", s.Pool, s.Model)
	}
	if strings.Contains(s.Body, "name:") || strings.Contains(s.Body, "---") {
		t.Errorf("Body still contains frontmatter: %q", s.Body)
	}
	if !strings.HasPrefix(s.Body, "Review {{target}} carefully.") {
		t.Errorf("Body = %q", s.Body)
	}
	if args := s.Arguments(); len(args) != 1 || args[0] != "target" {
		t.Errorf("Arguments = %v", args)
	}
}

func TestParseNoFrontmatter(t *testing.T) {
	s := Parse("Just instructions for {{who}}.\n", "plain-skill")
	if s.Name != "plain-skill" {
		t.Errorf("Name = %q, want fallback", s.Name)
	}
	if s.Description != "" || s.Pool != "" || s.Model != "" {
		t.Errorf("unexpected frontmatter fields: %+v", s)
	}
	if !strings.Contains(s.Body, "Just instructions") {
		t.Errorf("Body = %q", s.Body)
	}
}

func TestParseUnclosedFrontmatter(t *testing.T) {
	// A leading --- without a closing one: treat the whole file as body.
	s := Parse("---\nname: nope\nno closing delimiter\n", "fb")
	if s.Name != "fb" {
		t.Errorf("Name = %q, want fallback for unclosed frontmatter", s.Name)
	}
}

func TestRenderSubstitution(t *testing.T) {
	out := Render("Review {{target}} and {{ target }}; keep {{missing}}.", map[string]string{"target": "main.go"})
	if out != "Review main.go and main.go; keep {{missing}}." {
		t.Errorf("Render = %q", out)
	}
}

func TestLoadStore(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "b-skill.md"), []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a-plain.md"), []byte("plain body"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ignored.txt"), []byte("nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if st.Len() != 2 {
		t.Fatalf("Len = %d, want 2", st.Len())
	}
	list := st.List()
	if list[0].Name != "a-plain" || list[1].Name != "code-review" {
		t.Fatalf("List order/content: %v", []string{list[0].Name, list[1].Name})
	}
	if _, ok := st.Get("code-review"); !ok {
		t.Error("Get(code-review) failed")
	}
	if _, ok := st.Get("nope"); ok {
		t.Error("Get(nope) unexpectedly succeeded")
	}
}

func TestLoadMissingDir(t *testing.T) {
	st, err := Load(filepath.Join(t.TempDir(), "missing"))
	if err != nil {
		t.Fatalf("Load missing dir: %v", err)
	}
	if st.Len() != 0 {
		t.Fatalf("Len = %d, want 0", st.Len())
	}
}
