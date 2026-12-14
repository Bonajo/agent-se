package llm

import "testing"

func TestSanitizeDropsEmptyMessages(t *testing.T) {
	in := []Message{
		{Role: "user", Content: "hi"},
		{Role: "assistant", Content: ""},
		{Role: "assistant", Content: "   "},
		{Role: "user", Content: "again"},
	}
	out := sanitize(in)
	if len(out) != 2 {
		t.Fatalf("want 2 messages after sanitize, got %d: %+v", len(out), out)
	}
	for _, m := range out {
		if m.Content == "" {
			t.Fatal("empty message survived sanitize")
		}
	}
}

func TestSupported(t *testing.T) {
	for _, p := range []string{"anthropic", "openai", "mistral"} {
		if !Supported(p) {
			t.Errorf("provider %q should be supported", p)
		}
	}
	if Supported("bogus") {
		t.Error("bogus provider should not be supported")
	}
}
