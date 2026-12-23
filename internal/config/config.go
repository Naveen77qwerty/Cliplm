// Package config loads cliplm's JSON settings and resolves provider keys.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Naveen77qwerty/cliplm/internal/llm"
)

const DefaultPrompt = `You answer questions that the user copies to their clipboard, as text or as a screenshot.
Your reply is pasted exactly as you write it, so it must hold the final answer and nothing else.
- Settle the answer before you start writing.
- For a multiple-choice question, reply with only the correct option, such as "B" or "B) 3".
- Otherwise reply with a short, direct answer. Do not repeat the question.
- Never show your working, and never correct yourself in the reply: if you change
  your mind, give only the answer you ended up with.
- If you are unsure, give your best answer anyway.`

// Argv is a command line: a list of arguments, or a single string when none of
// them contains a space.
type Argv []string

func (a *Argv) UnmarshalJSON(data []byte) error {
	var list []string
	if err := json.Unmarshal(data, &list); err == nil {
		*a = list
		return nil
	}
	var line string
	if err := json.Unmarshal(data, &line); err != nil {
		return errors.New("a command must be a string or a list of arguments")
	}
	*a = strings.Fields(line)
	return nil
}

// Provider is one entry in the config file: either an AI tool in the terminal
// (command) or an OpenAI-compatible endpoint (base_url and model).
type Provider struct {
	Name string `json:"name"`

	// An AI tool installed in the terminal, such as claude, codex, opencode or
	// agy. {prompt} and {image} are filled in; see llm.Command.
	Command      Argv `json:"command,omitempty"`
	ImageCommand Argv `json:"image_command,omitempty"`

	// An OpenAI-compatible HTTP endpoint.
	BaseURL   string `json:"base_url,omitempty"`
	Model     string `json:"model,omitempty"`
	APIKeyEnv string `json:"api_key_env,omitempty"` // read from this environment variable
	APIKey    string `json:"api_key,omitempty"`     // or written directly in the file

	// How long to wait for this provider. Terminal tools are much slower than
	// endpoints, so each one may set its own.
	TimeoutSeconds int `json:"timeout_seconds,omitempty"`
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
			// AI tools in the terminal come first: they need no key, and one
			// that is not installed is skipped.
			{
				Name:         "claude",
				Command:      Argv{"claude", "-p", "{prompt}"},
				ImageCommand: Argv{"claude", "-p", "{prompt}\n\nThe question is in this image file: {image}"},
			},
			{
				Name:         "agy",
				Command:      Argv{"agy", "-p", "{prompt}"},
				ImageCommand: Argv{"agy", "-p", "{prompt}\n\nThe question is in this image file: {image}"},
			},
			{
				Name:         "codex",
				Command:      Argv{"codex", "exec", "--skip-git-repo-check", "{prompt}"},
				ImageCommand: Argv{"codex", "exec", "--skip-git-repo-check", "--image", "{image}", "{prompt}"},
			},
			{
				Name:         "opencode",
				Command:      Argv{"opencode", "run", "{prompt}"},
				ImageCommand: Argv{"opencode", "run", "--file", "{image}", "{prompt}"},
			},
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
		switch {
		case len(p.Command) > 0 && p.BaseURL != "":
			return Config{}, fmt.Errorf("%s: provider #%d (%q) has both command and base_url; use one or the other", path, i+1, p.Name)
		case len(p.Command) == 0 && (p.BaseURL == "" || p.Model == ""):
			return Config{}, fmt.Errorf("%s: provider #%d (%q) needs either command, or base_url and model", path, i+1, p.Name)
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

// Resolve turns config entries into backends that can actually be used here,
// using getenv to find API keys and look (exec.LookPath) to find terminal
// tools. An entry whose key is unset or whose tool is not installed is left
// out and named in skipped, so one machine's config works on another.
func (c Config) Resolve(getenv func(string) string, look func(string) (string, error)) (usable []llm.Backend, skipped []string) {
	for _, p := range c.Providers {
		timeout := time.Duration(p.TimeoutSeconds) * time.Second

		if len(p.Command) > 0 {
			if _, err := look(p.Command[0]); err != nil {
				skipped = append(skipped, fmt.Sprintf("%s (%s is not installed)", p.Name, p.Command[0]))
				continue
			}
			usable = append(usable, &llm.Command{
				ProviderName: p.Name,
				Argv:         p.Command,
				ImageArgv:    p.ImageCommand,
				Timeout:      timeout,
			})
			continue
		}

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
			Timeout:      timeout,
		})
	}
	return usable, skipped
}
