package llm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Command is an AI tool installed in the user's terminal, such as claude,
// codex, opencode or agy. It runs the tool once and reads the answer from its
// standard output, so any tool with a non-interactive mode works.
//
// Argv is the command and its arguments. Two placeholders are replaced:
//
//	{prompt}  the question, including the system prompt
//	{image}   the path to a temporary PNG file (screenshots only)
//
// If no argument contains {prompt}, the question is written to the tool's
// standard input instead. ImageArgv is used when the question is a screenshot;
// when it is empty, this backend reports that it cannot take screenshots and
// the client moves on to the next one.
type Command struct {
	ProviderName string
	Argv         []string
	ImageArgv    []string
	Timeout      time.Duration

	// goos overrides the operating system in tests; empty means this one.
	goos string
}

// operatingSystem is the system the tool will be started on.
func (c *Command) operatingSystem() string {
	if c.goos != "" {
		return c.goos
	}
	return runtime.GOOS
}

// rewritesArguments reports whether the system starts this tool through a
// command interpreter that alters its arguments on the way. Windows runs .bat
// and .cmd files through cmd.exe, which substitutes every %VAR% it recognises,
// so a question mentioning one would reach the tool altered and the value of
// that variable would leak into the prompt. Every other system hands the
// arguments to the program untouched.
func rewritesArguments(goos, bin string) bool {
	if goos != "windows" {
		return false
	}
	switch strings.ToLower(filepath.Ext(bin)) {
	case ".bat", ".cmd":
		return true
	}
	return false
}

func (c *Command) Name() string { return c.ProviderName }

func (c *Command) Ask(ctx context.Context, req Request) (string, error) {
	argv := c.Argv
	if len(req.Image) > 0 {
		if len(c.ImageArgv) == 0 {
			return "", errors.New("this tool is not set up for screenshots (add image_command)")
		}
		argv = c.ImageArgv
	}
	if len(argv) == 0 {
		return "", errors.New("no command configured")
	}

	workdir, imagePath, cleanup, err := prepareWorkspace(req.Image)
	if err != nil {
		return "", err
	}
	defer cleanup()

	// A tool given as a bare name has to be found on PATH, which is often
	// shorter for a program started by a keyboard shortcut than in a terminal.
	bin, err := exec.LookPath(argv[0])
	if err != nil {
		return "", fmt.Errorf("could not find %q; use its full path in the config: %w", argv[0], err)
	}

	prompt := buildPrompt(req)
	args, promptInArgs := expand(argv, prompt, imagePath, !rewritesArguments(c.operatingSystem(), bin))

	limit := orDefault(c.Timeout, 5*time.Minute)
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, args[1:]...)
	// Run in the empty directory holding the screenshot. AI tools restrict
	// themselves to their working directory, so a screenshot anywhere else is
	// refused, and an unrelated directory would feed them stray project files.
	cmd.Dir = workdir
	if !promptInArgs {
		stdin, err := promptFile(prompt)
		if err != nil {
			return "", err
		}
		defer func() { name := stdin.Name(); stdin.Close(); os.Remove(name) }()
		cmd.Stdin = stdin
	}
	// Ask for plain output, and make sure the tool does not wait for a
	// terminal that a keyboard shortcut never gives it.
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "CLICOLOR=0", "TERM=dumb")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()

	answer := strings.TrimSpace(stripANSI(stdout.String()))
	if runErr != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("gave no answer within %s", limit)
		}
		return "", fmt.Errorf("%w: %s", runErr, complaint(stderr.String(), answer))
	}
	if answer == "" {
		return "", fmt.Errorf("printed no answer: %s", complaint(stderr.String(), ""))
	}
	return answer, nil
}

// complaint is what to show the user when a tool fails. Tools disagree about
// which stream an error belongs on, so both are offered, the last lines first:
// that is where the reason usually is, after any progress output.
func complaint(stderr, stdout string) string {
	var parts []string
	for _, s := range []string{stderr, stdout} {
		if s = lastLines(stripANSI(s), 3); s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 {
		return "no output"
	}
	return truncate(strings.Join(parts, " / "), 400)
}

// lastLines returns the final n non-blank lines of s, joined by spaces.
func lastLines(s string, n int) string {
	var kept []string
	lines := strings.Split(s, "\n")
	for i := len(lines) - 1; i >= 0 && len(kept) < n; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			kept = append([]string{line}, kept...)
		}
	}
	return strings.Join(kept, " ")
}

// buildPrompt joins the system prompt and the question into the single piece of
// text a command-line tool takes.
func buildPrompt(req Request) string {
	parts := make([]string, 0, 2)
	for _, s := range []string{req.System, req.Text} {
		if strings.TrimSpace(s) != "" {
			parts = append(parts, strings.TrimSpace(s))
		}
	}
	return strings.Join(parts, "\n\n")
}

// expand fills in the placeholders and reports whether the prompt was put in
// the arguments rather than left for standard input. When keepPrompt is false
// the arguments holding {prompt} are left out altogether and the question goes
// to standard input, which no system rewrites.
func expand(argv []string, prompt, imagePath string, keepPrompt bool) (args []string, promptInArgs bool) {
	args = make([]string, 0, len(argv))
	for _, a := range argv {
		if strings.Contains(a, "{prompt}") {
			if !keepPrompt {
				continue
			}
			promptInArgs = true
			a = strings.ReplaceAll(a, "{prompt}", prompt)
		}
		args = append(args, strings.ReplaceAll(a, "{image}", imagePath))
	}
	return args, promptInArgs
}

// promptFile saves the question and hands back an open file to use as the
// tool's standard input. The tool is given a file rather than a pipe because
// on Windows these tools are .cmd shims, which cmd.exe runs without passing on
// the end of a pipe: a tool reading one would wait for input that never
// finishes. A file always has an end. It is kept outside the working directory
// so the tool does not find it sitting next to the screenshot.
func promptFile(prompt string) (*os.File, error) {
	f, err := os.CreateTemp("", "cliplm-prompt-*.txt")
	if err != nil {
		return nil, fmt.Errorf("could not save the question for the tool to read: %w", err)
	}
	if _, err := f.WriteString(prompt); err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		name := f.Name()
		f.Close()
		os.Remove(name)
		return nil, fmt.Errorf("could not save the question for the tool to read: %w", err)
	}
	return f, nil
}

// prepareWorkspace makes an empty directory for the tool to run in, holding
// the screenshot if there is one.
func prepareWorkspace(png []byte) (dir, imagePath string, cleanup func(), err error) {
	dir, err = os.MkdirTemp("", "cliplm-*")
	if err != nil {
		return "", "", func() {}, fmt.Errorf("could not make a working directory for the tool: %w", err)
	}
	cleanup = func() { os.RemoveAll(dir) }
	if len(png) == 0 {
		return dir, "", cleanup, nil
	}
	imagePath = filepath.Join(dir, "question.png")
	if err := os.WriteFile(imagePath, png, 0o600); err != nil {
		cleanup()
		return "", "", func() {}, fmt.Errorf("could not save the screenshot for the tool to read: %w", err)
	}
	return dir, imagePath, cleanup, nil
}

// ansi matches the escape sequences terminal tools print for colour and
// progress, which would otherwise end up in the answer.
var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\a\x1b]*(?:\a|\x1b\\)|\x1b[@-Z\\-_]`)

func stripANSI(s string) string { return ansi.ReplaceAllString(s, "") }
