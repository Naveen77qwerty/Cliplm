# Cliplm

A small command-line tool that reads text or a screenshot from your clipboard, asks a language model, and copies the answer back. Bind it to any key in your system's shortcut settings.

```
copy a question (or take a screenshot)  →  press your key  →  paste the answer
```

Written in Go as a learning project. Works with Gemini, OpenRouter, a local Ollama, or any OpenAI-compatible endpoint, tried in order, so one failing provider doesn't stop you.

## What it does

- Reads an image from the clipboard (PNG, JPEG or WebP), otherwise the text.
- Sends it to the first provider that answers; any failure (HTTP error, timeout, blocked or empty reply) moves on to the next.
- Copies the answer to the clipboard and shows a notification with a preview.
- Every outcome produces a notification, including errors, so a key press never fails silently.

## Install

```bash
go install github.com/Naveen77qwerty/cliplm@latest
cliplm init        # creates the config file
```

Then add an API key for at least one provider, either by exporting the variable it names (`GEMINI_API_KEY`, `OPENROUTER_API_KEY`) or by adding `"api_key": "..."` to the config file. A program started from a keyboard shortcut usually doesn't see your shell's variables, so the file is the reliable place.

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
- Providers are tried top to bottom. One with `api_key_env` set to an unset variable is skipped; one with no key settings (like a local model) is used without a key.
- The file is created readable only by you, since it may hold keys.

## Privacy

Pressing the key sends whatever is on your clipboard to the providers you configured, including anything sensitive you copied. Use a local model if that matters.

## Development

```bash
go test ./...
```

Tests cover the failure cases that bit the first (Python) version: silent API errors, empty replies skipping the fallback, a JPEG-only clipboard, a failed copy reported as success, and one key not being enough.

## License

GPL-3.0, see [LICENSE](LICENSE).
