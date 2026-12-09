package guard

import "testing"

func TestCheckAgyModel(t *testing.T) {
	banned := []string{"opus", "Opus", "OPUS", "claude-opus-4-6-thinking", "gemini-opus-high", " opus "}
	for _, m := range banned {
		if err := CheckAgyModel(m, false); err == nil {
			t.Errorf("CheckAgyModel(%q, false) = nil, want rejection", m)
		}
	}
	allowed := []string{"neon", "carbon", "hydrogen", "gemini-3.8-flash-high", "claude-sonnet-4-6", ""}
	for _, m := range allowed {
		if err := CheckAgyModel(m, false); err != nil {
			t.Errorf("CheckAgyModel(%q, false) = %v, want nil", m, err)
		}
		// Normal models are unaffected by the escape hatch either way.
		if err := CheckAgyModel(m, true); err != nil {
			t.Errorf("CheckAgyModel(%q, true) = %v, want nil", m, err)
		}
	}
	// Last resort: with allowExpensive the Opus names are unlocked.
	for _, m := range banned {
		if err := CheckAgyModel(m, true); err != nil {
			t.Errorf("CheckAgyModel(%q, true) = %v, want nil (last-resort unlock)", m, err)
		}
	}
}

func TestCheckKiroModel(t *testing.T) {
	banned := []string{"gpt-5.6-sol", "GPT-5.6-SOL", "Gpt-5.6-Sol", " gpt-5.6-sol "}
	for _, m := range banned {
		if err := CheckKiroModel(m, false); err == nil {
			t.Errorf("CheckKiroModel(%q, false) = nil, want rejection", m)
		}
		// Last resort: with allowExpensive the model is unlocked.
		if err := CheckKiroModel(m, true); err != nil {
			t.Errorf("CheckKiroModel(%q, true) = %v, want nil (last-resort unlock)", m, err)
		}
	}
	// Exact-match rule: lookalikes and other models must pass,
	// with or without the escape hatch.
	allowed := []string{"gpt-5.6-solace", "gpt-5.6-terra", "gpt-5.6-luna", "claude-sonnet-5.5", "claude-opus-5.5", "auto", ""}
	for _, m := range allowed {
		if err := CheckKiroModel(m, false); err != nil {
			t.Errorf("CheckKiroModel(%q, false) = %v, want nil", m, err)
		}
		if err := CheckKiroModel(m, true); err != nil {
			t.Errorf("CheckKiroModel(%q, true) = %v, want nil", m, err)
		}
	}
}
