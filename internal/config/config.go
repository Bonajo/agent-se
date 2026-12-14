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

	"golang.org/x/term"
)

// Config is the persisted first-run configuration.
type Config struct {
	Provider  string `json:"provider"`    // "anthropic", "openai", or "mistral"
	Model     string `json:"model"`       // provider-specific model id
	APIKeyEnv string `json:"api_key_env"` // env var that holds the API key
	StoredKey string `json:"api_key,omitempty"` // optional key stored locally, used when the env var is unset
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

// APIKey returns the API key: the environment variable wins if set,
// otherwise the locally stored key from setup is used.
func (c *Config) APIKey() (string, error) {
	if key := strings.TrimSpace(os.Getenv(c.APIKeyEnv)); key != "" {
		return key, nil
	}
	if key := strings.TrimSpace(c.StoredKey); key != "" {
		return key, nil
	}
	return "", fmt.Errorf("no API key available: export %s or re-run 'agent-se --reset' to enter it at setup", c.APIKeyEnv)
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
		fmt.Printf("%s is not set.\n", c.APIKeyEnv)
		fmt.Print("Enter your API key now to store it locally in ~/.agent-se/config.json (leave empty to use the env var later): ")
		key, err := readSecret(r)
		if err != nil {
			return nil, err
		}
		c.StoredKey = strings.TrimSpace(key)
		if c.StoredKey == "" {
			fmt.Printf("No key stored — export %s before running agent-se.\n", c.APIKeyEnv)
		}
	}
	if err := Save(c); err != nil {
		return nil, err
	}
	fmt.Printf("Saved config to ~/.agent-se/config.json (provider=%s model=%s)\n", c.Provider, c.Model)
	return c, nil
}

// readSecret reads a line without echo when stdin is a terminal, and falls
// back to a plain line read for piped input.
func readSecret(r *bufio.Reader) (string, error) {
	if term.IsTerminal(int(os.Stdin.Fd())) {
		raw, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println() // newline after the hidden input
		if err != nil {
			return "", err
		}
		return string(raw), nil
	}
	return r.ReadString('\n')
}
