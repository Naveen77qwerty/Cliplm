package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Naveen77qwerty/cliplm/internal/llm"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

// Old bug: an OpenRouter key alone did not work. Any single key must be enough.
func TestSingleKeyIsEnough(t *testing.T) {
	usable, skipped := Default().Resolve(env(map[string]string{"OPENROUTER_API_KEY": "k"}))
	if len(usable) != 1 || usable[0].Name() != "openrouter" {
		t.Fatalf("usable = %+v", usable)
	}
	if key := usable[0].(*llm.HTTP).APIKey; key != "k" {
		t.Fatalf("key = %q", key)
	}
	if len(skipped) != 1 {
		t.Fatalf("skipped = %v", skipped)
	}
}

func TestNoKeysUsableIsEmptyAndExplained(t *testing.T) {
	usable, skipped := Default().Resolve(env(nil))
	if len(usable) != 0 || len(skipped) != 2 {
		t.Fatalf("usable=%v skipped=%v", usable, skipped)
	}
}

func TestLocalProviderNeedsNoKey(t *testing.T) {
	c := Config{Providers: []Provider{{Name: "ollama", BaseURL: "http://localhost:11434/v1", Model: "m"}}}
	usable, _ := c.Resolve(env(nil))
	if len(usable) != 1 || usable[0].(*llm.HTTP).APIKey != "" {
		t.Fatalf("usable = %+v", usable)
	}
}

func TestLiteralKeyBeatsEnv(t *testing.T) {
	c := Config{Providers: []Provider{{Name: "p", BaseURL: "u", Model: "m", APIKey: "file", APIKeyEnv: "X"}}}
	usable, _ := c.Resolve(env(map[string]string{"X": "env"}))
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
	if err != nil || len(got.Providers) != 2 || got.MaxChars != 8000 {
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
