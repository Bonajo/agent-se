package config

import (
	"testing"

	"github.com/bonajo/agent-se/internal/llm"
)

// Every provider offered in first-run setup must be implemented by the
// LLM client and have a sane default model + key env var.
func TestAllConfigProvidersSupported(t *testing.T) {
	for provider, def := range DefaultFor {
		if !llm.Supported(provider) {
			t.Errorf("provider %q offered in setup but not supported by llm client", provider)
		}
		if def.Model == "" || def.KeyEnv == "" {
			t.Errorf("provider %q missing default model or key env", provider)
		}
	}
}

func TestAPIKeyPrefersEnvOverStored(t *testing.T) {
	c := &Config{Provider: "mistral", Model: "mistral-small-latest", APIKeyEnv: "MISTRAL_API_KEY", StoredKey: "stored-key"}
	t.Setenv("MISTRAL_API_KEY", "env-key")
	key, err := c.APIKey()
	if err != nil || key != "env-key" {
		t.Fatalf("env should win: key=%q err=%v", key, err)
	}
}

func TestAPIKeyFallsBackToStored(t *testing.T) {
	c := &Config{Provider: "mistral", Model: "mistral-small-latest", APIKeyEnv: "AGENT_SE_TEST_UNSET_KEY", StoredKey: "stored-key"}
	key, err := c.APIKey()
	if err != nil || key != "stored-key" {
		t.Fatalf("stored key should be used: key=%q err=%v", key, err)
	}
}

func TestAPIKeyMissing(t *testing.T) {
	c := &Config{Provider: "mistral", Model: "mistral-small-latest", APIKeyEnv: "AGENT_SE_TEST_UNSET_KEY"}
	if _, err := c.APIKey(); err == nil {
		t.Fatal("want error when neither env nor stored key is set")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	c := &Config{Provider: "mistral", Model: "mistral-small-latest", APIKeyEnv: "MISTRAL_API_KEY"}
	if err := Save(c); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if *loaded != *c {
		t.Fatalf("round trip mismatch: got %+v want %+v", loaded, c)
	}
}
