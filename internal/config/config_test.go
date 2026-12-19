package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Naveen77qwerty/cliplm/internal/llm"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

// installed makes the named tools look present and everything else missing.
func installed(names ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		for _, n := range names {
			if n == name {
				return "/usr/bin/" + n, nil
			}
		}
		return "", errors.New("not found")
	}
}

// nothingInstalled is for tests about HTTP providers only.
var nothingInstalled = installed()

// Old bug: an OpenRouter key alone did not work. Any single key must be enough.
func TestSingleKeyIsEnough(t *testing.T) {
	usable, skipped := Default().Resolve(env(map[string]string{"OPENROUTER_API_KEY": "k"}), nothingInstalled)
	if len(usable) != 1 || usable[0].Name() != "openrouter" {
		t.Fatalf("usable = %+v", usable)
	}
	if key := usable[0].(*llm.HTTP).APIKey; key != "k" {
		t.Fatalf("key = %q", key)
	}
	if len(skipped) != len(Default().Providers)-1 {
		t.Fatalf("skipped = %v", skipped)
	}
}

func TestNoKeysUsableIsEmptyAndExplained(t *testing.T) {
	usable, skipped := Default().Resolve(env(nil), nothingInstalled)
	if len(usable) != 0 || len(skipped) != len(Default().Providers) {
		t.Fatalf("usable=%v skipped=%v", usable, skipped)
	}
}

func TestLocalProviderNeedsNoKey(t *testing.T) {
	c := Config{Providers: []Provider{{Name: "ollama", BaseURL: "http://localhost:11434/v1", Model: "m"}}}
	usable, _ := c.Resolve(env(nil), nothingInstalled)
	if len(usable) != 1 || usable[0].(*llm.HTTP).APIKey != "" {
		t.Fatalf("usable = %+v", usable)
	}
}

func TestLiteralKeyBeatsEnv(t *testing.T) {
	c := Config{Providers: []Provider{{Name: "p", BaseURL: "u", Model: "m", APIKey: "file", APIKeyEnv: "X"}}}
	usable, _ := c.Resolve(env(map[string]string{"X": "env"}), nothingInstalled)
	if usable[0].(*llm.HTTP).APIKey != "file" {
		t.Fatalf("key = %q", usable[0].(*llm.HTTP).APIKey)
	}
}

func TestWriteThenLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.json")
	if err := Write(path, Default()); err != nil {
		t.Fatal(err)
	}
	// Windows has no Unix permission bits (Go always reports 0666 there); the
	// file is protected by the per-user %AppData% folder instead.
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(path)
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %v", info.Mode().Perm())
		}
	}
	got, err := Load(path)
	if err != nil || len(got.Providers) != len(Default().Providers) || got.MaxChars != 8000 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if err := Write(path, Default()); err == nil {
		t.Fatal("Write must not overwrite an existing config")
	}
}

func TestLoadMissingSuggestsInit(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "nope.json"))
	if err == nil || !strings.Contains(err.Error(), "cliplm init") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadRejectsIncompleteProvider(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.json")
	os.WriteFile(path, []byte(`{"providers":[{"name":"x"}]}`), 0o600)
	if _, err := Load(path); err == nil {
		t.Fatal("want error")
	}
}

// A terminal tool that is installed is used; one that is not is skipped, so the
// same config works on a machine with a different set of tools.
func TestOnlyInstalledToolsAreUsed(t *testing.T) {
	usable, skipped := Default().Resolve(env(nil), installed("codex"))
	if len(usable) != 1 || usable[0].Name() != "codex" {
		t.Fatalf("usable = %v", names(usable))
	}
	if !strings.Contains(strings.Join(skipped, " "), "claude (claude is not installed)") {
		t.Fatalf("skipped = %v", skipped)
	}
}

func TestToolsComeBeforeEndpoints(t *testing.T) {
	usable, _ := Default().Resolve(env(map[string]string{"GEMINI_API_KEY": "k"}), installed("claude"))
	if got := names(usable); len(got) != 2 || got[0] != "claude" || got[1] != "gemini" {
		t.Fatalf("order = %v", got)
	}
}

func TestCommandProviderCarriesItsPlaceholdersAndTimeout(t *testing.T) {
	c := Config{Providers: []Provider{{
		Name:           "tool",
		Command:        Argv{"tool", "-p", "{prompt}"},
		ImageCommand:   Argv{"tool", "-p", "{prompt}", "--image", "{image}"},
		TimeoutSeconds: 90,
	}}}
	usable, _ := c.Resolve(env(nil), installed("tool"))
	if len(usable) != 1 {
		t.Fatalf("usable = %v", names(usable))
	}
	cmd := usable[0].(*llm.Command)
	if len(cmd.Argv) != 3 || len(cmd.ImageArgv) != 5 || cmd.Timeout != 90*time.Second {
		t.Fatalf("command = %+v", cmd)
	}
}

func TestCommandAcceptsAStringOrAList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.json")
	os.WriteFile(path, []byte(`{"providers":[
		{"name":"a","command":"claude -p"},
		{"name":"b","command":["claude","-p","{prompt}"]}
	]}`), 0o600)
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Argv{"claude", "-p"}); !slices.Equal(got.Providers[0].Command, want) {
		t.Fatalf("string form = %v", got.Providers[0].Command)
	}
	if len(got.Providers[1].Command) != 3 {
		t.Fatalf("list form = %v", got.Providers[1].Command)
	}
}

func TestLoadRejectsCommandAndEndpointTogether(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.json")
	os.WriteFile(path, []byte(`{"providers":[{"name":"x","command":"claude -p","base_url":"u","model":"m"}]}`), 0o600)
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "one or the other") {
		t.Fatalf("err = %v", err)
	}
}

func names(bs []llm.Backend) []string {
	out := make([]string, len(bs))
	for i, b := range bs {
		out[i] = b.Name()
	}
	return out
}
