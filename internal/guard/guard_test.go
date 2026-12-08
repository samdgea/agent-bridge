package guard

import "testing"

func TestCheckAgyModel(t *testing.T) {
	banned := []string{"opus", "Opus", "OPUS", "claude-opus-4-6-thinking", "gemini-opus-high", " opus "}
	for _, m := range banned {
		if err := CheckAgyModel(m); err == nil {
			t.Errorf("CheckAgyModel(%q) = nil, want rejection", m)
		}
	}
	allowed := []string{"neon", "carbon", "hydrogen", "gemini-3.8-flash-high", "claude-sonnet-4-6", ""}
	for _, m := range allowed {
		if err := CheckAgyModel(m); err != nil {
			t.Errorf("CheckAgyModel(%q) = %v, want nil", m, err)
		}
	}
}

func TestCheckKiroModel(t *testing.T) {
	banned := []string{"gpt-5.6-sol", "GPT-5.6-SOL", "Gpt-5.6-Sol", " gpt-5.6-sol "}
	for _, m := range banned {
		if err := CheckKiroModel(m); err == nil {
			t.Errorf("CheckKiroModel(%q) = nil, want rejection", m)
		}
	}
	// Exact-match rule: lookalikes and other models must pass.
	allowed := []string{"gpt-5.6-solace", "gpt-5.6-terra", "gpt-5.6-luna", "claude-sonnet-5.5", "claude-opus-5.5", "auto", ""}
	for _, m := range allowed {
		if err := CheckKiroModel(m); err != nil {
			t.Errorf("CheckKiroModel(%q) = %v, want nil", m, err)
		}
	}
}
