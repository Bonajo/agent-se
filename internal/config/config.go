// Package config handles first-run setup and local configuration for agent-se.
// The app is BYOK: the learner supplies their own API key via an environment
// variable; we never store or proxy the key itself.
package config

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Config is the persisted first-run configuration.
type Config struct {
	Provider  string `json:"provider"`    // "anthropic" or "openai"
	Model     string `json:"model"`       // provider-specific model id
	APIKeyEnv string `json:"api_key_env"` // env var that holds the API key
}

// DefaultFor maps a provider to its default model and key env var.
var DefaultFor = map[string]struct{ Model, KeyEnv string }{
	"anthropic": {Model: "claude-haiku-4-5", KeyEnv: "ANTHROPIC_API_KEY"},
	"openai":    {Model: "gpt-4o-mini", KeyEnv: "OPENAI_API_KEY"},
	"mistral":   {Model: "mistral-small-latest", KeyEnv: "MISTRAL_API_KEY"},
}

// Dir returns the agent-se state directory (~/.agent-se), creating it if needed.
func Dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	d := filepath.Join(home, ".agent-se")
	if err := os.MkdirAll(d, 0o700); err != nil {
		return "", err
	}
	return d, nil
}

func path() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "config.json"), nil
}

// Load reads the saved config, if present.
func Load() (*Config, error) {
	p, err := path()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("corrupt config at %s: %w", p, err)
	}
	return &c, nil
}

// Save persists the config with owner-only permissions.
func Save(c *Config) error {
	p, err := path()
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, raw, 0o600)
}

// APIKey returns the API key from the environment, or an error if unset.
func (c *Config) APIKey() (string, error) {
	key := strings.TrimSpace(os.Getenv(c.APIKeyEnv))
	if key == "" {
		return "", fmt.Errorf("environment variable %s is not set — export your API key first", c.APIKeyEnv)
	}
	return key, nil
}

// Ensure returns the saved config, running the first-run prompt if missing.
// If reset is true, any saved config is discarded first.
func Ensure(reset bool) (*Config, error) {
	if reset {
		if p, err := path(); err == nil {
			_ = os.Remove(p)
		}
	}
	if c, err := Load(); err == nil {
		return c, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return prompt()
}

// prompt runs the interactive first-run setup on stdin/stdout.
func prompt() (*Config, error) {
	r := bufio.NewReader(os.Stdin)
	fmt.Println("Welcome to agent-se — a 30-minute interactive tutor for agentic software engineering.")
	fmt.Println()
	fmt.Println("You bring your own API key (BYOK). Choose a provider:")
	fmt.Println("  1) Anthropic (Claude)   — uses ANTHROPIC_API_KEY")
	fmt.Println("  2) OpenAI (GPT)         — uses OPENAI_API_KEY")
	fmt.Println("  3) Mistral              — uses MISTRAL_API_KEY")
	fmt.Print("Choice [1/2/3]: ")
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	var provider string
	switch strings.TrimSpace(line) {
	case "1", "anthropic", "Anthropic":
		provider = "anthropic"
	case "2", "openai", "OpenAI":
		provider = "openai"
	case "3", "mistral", "Mistral":
		provider = "mistral"
	default:
		return nil, fmt.Errorf("invalid choice %q", strings.TrimSpace(line))
	}
	def := DefaultFor[provider]
	fmt.Printf("Model [%s]: ", def.Model)
	line, err = r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	model := strings.TrimSpace(line)
	if model == "" {
		model = def.Model
	}
	c := &Config{Provider: provider, Model: model, APIKeyEnv: def.KeyEnv}
	if _, err := c.APIKey(); err != nil {
		fmt.Printf("Warning: %v\n", err)
	}
	if err := Save(c); err != nil {
		return nil, err
	}
	fmt.Printf("Saved config to ~/.agent-se/config.json (provider=%s model=%s)\n", c.Provider, c.Model)
	return c, nil
}
