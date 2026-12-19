# Cliplm

A small command-line tool that reads text or a screenshot from your clipboard, asks a language model, and copies the answer back. Bind it to any key in your system's shortcut settings.

```
copy a question (or take a screenshot)  →  press your key  →  paste the answer
```

Written in Go as a learning project. It answers with whatever you already have:

- **An AI tool in your terminal** — `claude`, `codex`, `opencode`, `agy` or any other with a non-interactive mode. No API key needed.
- **An OpenAI-compatible endpoint** — Gemini, OpenRouter, a local Ollama, or anything else that speaks the same protocol.

Providers are tried in order, so one that is missing, broken or out of quota doesn't stop you.

## What it does

- Reads an image from the clipboard (PNG, JPEG or WebP), otherwise the text.
- Sends it to the first provider that answers; any failure (tool not installed, HTTP error, timeout, blocked or empty reply) moves on to the next.
- Copies the answer to the clipboard and shows a notification with a preview.
- Every outcome produces a notification, including errors, so a key press never fails silently.

## Install

```bash
go install github.com/Naveen77qwerty/cliplm@latest
cliplm init        # creates the config file
```

If you already have an AI tool in your terminal, that's all the setup there is: the default config lists `claude`, `agy`, `codex` and `opencode`, and uses whichever ones are installed.

To use an HTTP endpoint instead, add an API key for it, either by exporting the variable it names (`GEMINI_API_KEY`, `OPENROUTER_API_KEY`) or by adding `"api_key": "..."` to the config file. A program started from a keyboard shortcut usually doesn't see your shell's variables, so the file is the reliable place.

| System | Config file |
|---|---|
| Linux | `~/.config/cliplm/config.json` |
| macOS | `~/Library/Application Support/cliplm/config.json` |
| Windows | `%AppData%\cliplm\config.json` |

On Linux, copying needs a Wayland compositor with data-control support (Hyprland, Sway, KDE) or an X server. GNOME on Wayland works through XWayland.

## Bind a key

`cliplm` runs once and exits. Make your system run it when you press a key:

| System | How |
|---|---|
| Hyprland | `bind = , F9, exec, cliplm` in `hyprland.conf` |
| Sway | `bindsym F9 exec cliplm` |
| GNOME | Settings → Keyboard → Custom Shortcuts → command `cliplm` |
| KDE | System Settings → Shortcuts → Add Command |
| Windows | Shortcut to `cliplm.exe` → Properties → Shortcut key (or AutoHotkey) |
| macOS | Shortcuts app → "Run Shell Script" → Add Keyboard Shortcut |

If `cliplm` isn't found from a shortcut, use the full path to the binary.

## Config

```json
{
  "prompt": "You answer questions that the user copies...",
  "max_chars": 8000,
  "providers": [
    {
      "name": "claude",
      "command": ["claude", "-p", "{prompt}"],
      "image_command": ["claude", "-p", "{prompt}\n\nThe question is in this image file: {image}"]
    },
    {
      "name": "gemini",
      "base_url": "https://generativelanguage.googleapis.com/v1beta/openai",
      "model": "gemini-3.6-flash",
      "api_key_env": "GEMINI_API_KEY"
    },
    {
      "name": "local",
      "base_url": "http://localhost:11434/v1",
      "model": "llama3.2"
    }
  ]
}
```

- `prompt` is the system prompt; edit it for your subject.
- Providers are tried top to bottom. One is skipped when its tool isn't installed, or when `api_key_env` names a variable that isn't set. A provider with no key settings (like a local model) is used without a key.
- `timeout_seconds` sets how long to wait for one provider. Terminal tools default to 5 minutes, endpoints to 60 seconds.
- The file is created readable only by you, since it may hold keys.

## Using any terminal AI tool

A provider with a `command` runs that tool once and reads the answer from its standard output. Two placeholders are filled in:

| Placeholder | Becomes |
|---|---|
| `{prompt}` | your question, with the system prompt in front of it |
| `{image}` | the path to the screenshot, for `image_command` |

If no argument contains `{prompt}`, the question is written to the tool's standard input instead. `image_command` is used when you copied a screenshot; without it, that provider is skipped for screenshots and a provider that can see images gets its turn.

These are in the default config, checked against the real tools:

| Tool | `command` |
|---|---|
| Claude Code | `["claude", "-p", "{prompt}"]` |
| agy | `["agy", "-p", "{prompt}"]` |
| Codex | `["codex", "exec", "--skip-git-repo-check", "{prompt}"]` |
| opencode | `["opencode", "run", "{prompt}"]` |

To add another tool, give it whatever argument makes it answer once and exit, such as a print, run or exec mode. A single string works too when no argument has spaces: `"command": "aichat {prompt}"`.

Two things worth knowing:

- The tool runs in an empty temporary directory, so it can read the screenshot and won't pick up files from whatever folder you happen to be in.
- Only standard output becomes the answer, so progress messages a tool writes to standard error are ignored. If a tool mixes its chatter into the answer, look for a quieter mode.

## Privacy

Pressing the key sends whatever is on your clipboard to the providers you configured, including anything sensitive you copied. Use a local model if that matters.

## Development

```bash
go test ./...
```

Tests cover the failure cases that bit the first (Python) version: silent API errors, empty replies skipping the fallback, a JPEG-only clipboard, a failed copy reported as success, and one key not being enough. Terminal tools are tested against a fake tool, so the suite needs nothing installed.

To try the code against a tool you really have:

```bash
CLIPLM_REAL_TOOL="claude -p {prompt}" go test ./internal/llm/ -run RealTool -v
```

## License

GPL-3.0, see [LICENSE](LICENSE).
