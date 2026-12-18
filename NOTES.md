# Cliplm: project notes

Everything learned about the old Python `clipboard-llm` project, plus the plan for this Go rewrite. Written 2026-12-18 as a handoff, so a new session can pick up without the old conversation.

Old commits are saved as a git bundle at `~/Documents/Repos/clipboard-llm-backup/clipboard-llm.bundle` (restore with `git clone clipboard-llm.bundle`). That folder also holds a shorter copy of these notes.

## Goal

A short project to learn Go. Copy text or a screenshot, press a key, and the answer is copied back to the clipboard with a notification. It should work for any subject and on any OS, without a separate version per OS or window manager. The repo stays private while building and goes public when finished.

Suggested repo description: *Press a key to send your clipboard text or screenshot to an LLM and get the answer back. Written in Go.*

## What the old Python script did

One file, `clipboard_llm.py`, about 520 lines:

1. Read key presses straight from `/dev/input/event3` with `evdev` and waited for F9.
2. Checked the clipboard for a PNG (`wl-paste --type image/png`), then fell back to text of 3 to 8000 characters.
3. A background thread sent it to `gemini-3.6-flash` with a Theory of Computation system prompt that asked for the answer only.
4. On quota errors it tried a second Gemini key, then OpenRouter's free models (`openrouter/free`).
5. It copied the answer back with `wl-copy` and sent a `notify-send` notification with the first 80 characters.

Earlier versions: a Tk popup toggled with F10 was replaced by notifications.

## Problems found by running the old code

All confirmed by running the real script with network and clipboard faked, except the JPEG case, where `wl-paste` was simulated.

| Situation | What happened |
|---|---|
| API or network error | No notification, only terminal output |
| Gemini blocked or returned nothing | `ValueError`, and the OpenRouter fallback was skipped |
| Clipboard held only a JPEG | Its raw bytes were sent as text |
| Copying the answer failed | The notification still said it was copied |
| Only an OpenRouter key was set | Refused to run, despite the README |
| Run with `sudo` | Fell back to `wayland-0` while the real display was `wayland-1` |
| Error text contained "429" anywhere | Treated as a quota limit |
| Second keyboard | Ignored, since only `event3` was read |

Also: `google-generativeai` has ended support (replacement: `google-genai`), and whatever is on the clipboard when the key is pressed gets sent, passwords included.

**Turn each row into a test in the new project.**

## Design for Cliplm (suggested, not final)

- **Run once per keypress.** The program reads the clipboard, asks a model, copies the answer, notifies and exits. The user binds it to a key in the OS's own shortcut settings (Hyprland bind, GNOME/KDE shortcuts, Windows shortcut, macOS Shortcuts). No key listener, no `/dev/input`, no `input` group.
- **Clipboard:** try [golang-design/clipboard](https://github.com/golang-design/clipboard), which from a search handles text and images on Linux (including Wayland), macOS and Windows without cgo. On GNOME Wayland it likely needs the X11 compatibility layer, because GNOME lacks the data-control feature. Verify this early.
- **Linux catch:** copied data can vanish when the program that copied it exits. Since Cliplm runs once, it has to leave a small helper running or hand off to `wl-copy`. Prototype this first.
- **Models:** plain HTTP to OpenAI-style endpoints (Gemini's OpenAI-compatible endpoint, OpenRouter, a local Ollama), tried in order from a config file. Any single key works.
- **Prompt:** one short general prompt the user can edit. "Answer only" suits multiple choice but not open questions, so ask for a concise answer instead.
- **Notifications:** a cross-platform library (for example `gen2brain/beeep`), unverified. Test early.
- **Testing:** unit tests per row of the table above. GitHub Actions can run tests on Linux, Windows and macOS, but someone still has to try the hotkey and notification on each real system.

## Build order

1. Read text from the clipboard, ask one model, print the answer.
2. Copy the answer back and notify.
3. Add fallback models.
4. Add screenshots.

## This machine

Hyprland on Wayland (`wayland-1`), noctalia serving notifications (not SwayNC), a built-in keyboard (`event3`) and an external BY Tech keyboard (`event16`), Go 1.27.5, `wl-clipboard` installed, `xclip` not installed. The user is in the `input` group.

## Working preference

The user wants to learn Go: write the code themselves where possible, with review and explanation, rather than having everything generated.
