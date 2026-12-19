// Package config loads cliplm's JSON settings and resolves provider keys.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Naveen77qwerty/cliplm/internal/llm"
)

const DefaultPrompt = `You answer questions that the user copies to their clipboard, as text or as a screenshot.
- If it is a multiple-choice question, reply with only the correct option (for example "B" or the option text).
- Otherwise reply with a short, direct answer. Do not repeat the question.
- If you are unsure, give your best answer anyway.`

// Provider is one entry in the config file.
type Provider struct {
	Name      string `json:"name"`
	BaseURL   string `json:"base_url"`
	Model     string `json:"model"`
	APIKeyEnv string `json:"api_key_env,omitempty"` // read from this environment variable
	APIKey    string `json:"api_key,omitempty"`     // or written directly in the file
}

// Config is the whole settings file.
type Config struct {
	Prompt    string     `json:"prompt"`
	MaxChars  int        `json:"max_chars"`
	Providers []Provider `json:"providers"`
}

// Default is what `cliplm init` writes.
func Default() Config {
	return Config{
		Prompt:   DefaultPrompt,
		MaxChars: 8000,
		Providers: []Provider{
			{
				Name:      "gemini",
				BaseURL:   "https://generativelanguage.googleapis.com/v1beta/openai",
				Model:     "gemini-3.6-flash",
				APIKeyEnv: "GEMINI_API_KEY",
			},
			{
				Name:      "openrouter",
				BaseURL:   "https://openrouter.ai/api/v1",
				Model:     "openrouter/free",
				APIKeyEnv: "OPENROUTER_API_KEY",
			},
		},
	}
}

// Path is where the config file lives, e.g. ~/.config/cliplm/config.json.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "cliplm", "config.json"), nil
}

// Load reads and validates the config file.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("no config at %s (run `cliplm init` to create one)", path)
	}
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	if strings.TrimSpace(c.Prompt) == "" {
		c.Prompt = DefaultPrompt
	}
	if c.MaxChars <= 0 {
		c.MaxChars = 8000
	}
	for i, p := range c.Providers {
		if p.BaseURL == "" || p.Model == "" {
			return Config{}, fmt.Errorf("%s: provider #%d (%q) needs base_url and model", path, i+1, p.Name)
		}
	}
	return c, nil
}

// Write saves a config, readable only by the user because it may hold keys.
// It refuses to overwrite an existing file.
func Write(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(data, '\n'))
	return err
}

// Resolve turns config entries into usable providers. An entry whose key
// variable is unset is skipped and reported in skipped; an entry with no key
// settings at all is kept without a key (a local model).
func (c Config) Resolve(getenv func(string) string) (usable []llm.Backend, skipped []string) {
	for _, p := range c.Providers {
		key := strings.TrimSpace(p.APIKey)
		if key == "" && p.APIKeyEnv != "" {
			key = strings.TrimSpace(getenv(p.APIKeyEnv))
			if key == "" {
				skipped = append(skipped, fmt.Sprintf("%s (set %s)", p.Name, p.APIKeyEnv))
				continue
			}
		}
		usable = append(usable, &llm.HTTP{
			ProviderName: p.Name,
			BaseURL:      p.BaseURL,
			APIKey:       key,
			Model:        p.Model,
		})
	}
	return usable, skipped
}
