// Package skills loads agent-bridge's skill files: Markdown
// documents with a small hand-parsed frontmatter header. Skills are
// served to the orchestrator as MCP prompts (prompts/list,
// prompts/get), so one skill definition can be attached to a
// delegation to either worker pool.
//
// File format:
//
//	---
//	name: code-review
//	description: Review kode fokus bug & keamanan
//	pool: kiro
//	model: claude-sonnet-5.5
//	---
//	<instruction body, may contain {{placeholders}}>
//
// Parsing is deliberately tolerant: a file without frontmatter is
// still a skill, named after its file. Unknown frontmatter keys are
// ignored.
package skills

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Skill is one parsed skill file.
type Skill struct {
	Name        string
	Description string
	Pool        string // suggested pool: "agy" | "kiro" (advisory)
	Model       string // suggested model id/codename (advisory)
	Body        string // instruction text, frontmatter removed
}

// Arguments returns the sorted, de-duplicated {{placeholder}} names
// occurring in the body — the arguments prompts/get accepts.
func (s Skill) Arguments() []string {
	return Placeholders(s.Body)
}

var placeholderRe = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_.-]+)\s*\}\}`)

// Placeholders extracts {{key}} names from text.
func Placeholders(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range placeholderRe.FindAllStringSubmatch(text, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	sort.Strings(out)
	return out
}

// Render substitutes {{key}} placeholders from args. Placeholders
// without a matching argument are left as-is.
func Render(body string, args map[string]string) string {
	return placeholderRe.ReplaceAllStringFunc(body, func(m string) string {
		key := placeholderRe.FindStringSubmatch(m)[1]
		if v, ok := args[key]; ok {
			return v
		}
		return m
	})
}

// Parse parses one skill file's content. fallbackName (usually the
// file's base name without extension) is used when the frontmatter
// has no name.
func Parse(content, fallbackName string) Skill {
	s := Skill{Name: fallbackName}
	body := content
	if strings.HasPrefix(content, "---\n") || strings.HasPrefix(content, "---\r\n") {
		rest := strings.TrimPrefix(content, "---")
		rest = strings.TrimPrefix(rest, "\r\n")
		rest = strings.TrimPrefix(rest, "\n")
		if idx := indexFrontmatterEnd(rest); idx >= 0 {
			header := rest[:idx]
			body = rest[idx:]
			// Drop the closing delimiter line itself.
			if i := strings.Index(body, "\n"); i >= 0 {
				body = body[i+1:]
			} else {
				body = ""
			}
			for _, line := range strings.Split(header, "\n") {
				k, v, ok := strings.Cut(strings.TrimSpace(line), ":")
				if !ok {
					continue
				}
				v = strings.TrimSpace(v)
				switch strings.ToLower(strings.TrimSpace(k)) {
				case "name":
					if v != "" {
						s.Name = v
					}
				case "description":
					s.Description = v
				case "pool":
					s.Pool = v
				case "model":
					s.Model = v
				}
			}
		}
	}
	s.Body = strings.TrimSpace(body)
	return s
}

// indexFrontmatterEnd returns the byte index where the closing
// "---" line starts in rest, or -1 when there is none.
func indexFrontmatterEnd(rest string) int {
	offset := 0
	for _, line := range strings.SplitAfter(rest, "\n") {
		if strings.TrimSpace(line) == "---" {
			return offset
		}
		offset += len(line)
	}
	return -1
}

// Store is a loaded set of skills, keyed by name.
type Store struct {
	Dir    string
	skills map[string]Skill
	order  []string
}

// Empty returns an empty store (used when loading fails).
func Empty() *Store {
	return &Store{skills: map[string]Skill{}}
}

// Load reads every *.md file in dir. A missing directory is not an
// error: it yields an empty store (prompts/list then returns an
// empty list). Unreadable individual files are skipped.
func Load(dir string) (*Store, error) {
	st := &Store{Dir: dir, skills: map[string]Skill{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return st, nil
		}
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		fallback := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		sk := Parse(string(b), fallback)
		if _, dup := st.skills[sk.Name]; !dup {
			st.order = append(st.order, sk.Name)
		}
		st.skills[sk.Name] = sk
	}
	sort.Strings(st.order)
	return st, nil
}

// List returns all skills, sorted by name.
func (st *Store) List() []Skill {
	out := make([]Skill, 0, len(st.order))
	for _, name := range st.order {
		out = append(out, st.skills[name])
	}
	return out
}

// Get returns the named skill.
func (st *Store) Get(name string) (Skill, bool) {
	sk, ok := st.skills[name]
	return sk, ok
}

// Len reports how many skills are loaded.
func (st *Store) Len() int { return len(st.order) }

// DefaultDir resolves the skills directory:
//
//  1. $AGENT_BRIDGE_SKILLS_DIR
//  2. a skills/ folder next to the running binary, when it exists
//  3. ~/.config/agent-bridge/skills/
func DefaultDir() string {
	if v := os.Getenv("AGENT_BRIDGE_SKILLS_DIR"); v != "" {
		return v
	}
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "skills")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "skills"
	}
	return filepath.Join(home, ".config", "agent-bridge", "skills")
}
