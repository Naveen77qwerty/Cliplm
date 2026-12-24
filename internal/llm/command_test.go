package llm

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// fakeTool lets this test binary stand in for a terminal AI tool, so the tests
// run on every operating system without shell scripts.
func fakeTool(t *testing.T, mode string, argv ...string) *Command {
	t.Helper()
	t.Setenv("CLIPLM_FAKE_TOOL", mode)
	args := append([]string{os.Args[0], "-test.run=TestFakeTool", "--"}, argv...)
	return &Command{ProviderName: "fake", Argv: args, Timeout: 10 * time.Second}
}

// TestFakeTool is the fake tool itself: it only does anything when run as a
// child process with CLIPLM_FAKE_TOOL set.
func TestFakeTool(t *testing.T) {
	mode := os.Getenv("CLIPLM_FAKE_TOOL")
	if mode == "" {
		t.Skip("helper process, not a real test")
	}
	args := os.Args
	for len(args) > 0 {
		if args[0] == "--" {
			args = args[1:]
			break
		}
		args = args[1:]
	}

	switch mode {
	case "echo-stdin":
		io.Copy(os.Stdout, os.Stdin)
	case "echo-args":
		fmt.Println(strings.Join(args, "|"))
	case "report-image":
		b, err := os.ReadFile(args[0])
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot read image:", err)
			os.Exit(1)
		}
		fmt.Printf("image has %d bytes\n", len(b))
	case "pwd":
		dir, _ := os.Getwd()
		entries, _ := os.ReadDir(dir)
		names := make([]string, len(entries))
		for i, e := range entries {
			names[i] = e.Name()
		}
		fmt.Printf("%s contains [%s]\n", dir, strings.Join(names, " "))
	case "coloured":
		fmt.Println("\x1b[1;32mB\x1b[0m\x1b[?25h")
	case "fail":
		fmt.Fprintln(os.Stderr, "not logged in")
		os.Exit(3)
	case "silent":
		fmt.Fprintln(os.Stderr, "nothing to say")
	case "hang":
		// Sleep rather than block forever: a goroutine with nothing to wait for
		// trips Go's deadlock detector, which would kill this process with a
		// stack trace instead of leaving it hanging for the time limit to cut off.
		time.Sleep(time.Hour)
	case "needs-tty":
		if _, err := io.ReadAll(os.Stdin); err != nil {
			fmt.Fprintln(os.Stderr, "stdin error:", err)
			os.Exit(1)
		}
		fmt.Println("stdin closed cleanly")
	}
	os.Exit(0)
}

var background = context.Background()

func TestPromptGoesToStdinByDefault(t *testing.T) {
	c := fakeTool(t, "echo-stdin")
	got, err := c.Ask(background, Request{System: "be brief", Text: "what is a DFA?"})
	if err != nil || got != "be brief\n\nwhat is a DFA?" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestPromptPlaceholderGoesIntoArguments(t *testing.T) {
	c := fakeTool(t, "echo-args", "-p", "{prompt}")
	got, err := c.Ask(background, Request{Text: "hello"})
	if err != nil || got != "-p|hello" {
		t.Fatalf("got %q, %v", got, err)
	}
}

// A tool started from a keyboard shortcut has no terminal, so it must not be
// left waiting for input it will never get.
func TestStdinIsClosedWhenThePromptIsInTheArguments(t *testing.T) {
	c := fakeTool(t, "needs-tty", "{prompt}")
	got, err := c.Ask(background, Request{Text: "hello"})
	if err != nil || got != "stdin closed cleanly" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestScreenshotIsWrittenToAFileTheToolCanRead(t *testing.T) {
	c := fakeTool(t, "report-image")
	c.ImageArgv = append(c.Argv, "{image}")
	got, err := c.Ask(background, Request{Image: []byte("pretend-png-bytes")})
	if err != nil || got != "image has 17 bytes" {
		t.Fatalf("got %q, %v", got, err)
	}
}

// AI tools only read files inside their working directory, so the tool must be
// run in the directory holding the screenshot, and nothing else.
func TestToolRunsInAnEmptyDirectoryHoldingTheScreenshot(t *testing.T) {
	c := fakeTool(t, "pwd")
	c.ImageArgv = c.Argv
	got, err := c.Ask(background, Request{Image: []byte("x")})
	if err != nil || !strings.HasSuffix(got, "contains [question.png]") {
		t.Fatalf("got %q, %v", got, err)
	}

	c = fakeTool(t, "pwd")
	got, err = c.Ask(background, Request{Text: "q"})
	if err != nil || !strings.HasSuffix(got, "contains []") {
		t.Fatalf("text run should get an empty directory: %q, %v", got, err)
	}
}

func TestTemporaryScreenshotIsDeletedAfterwards(t *testing.T) {
	c := fakeTool(t, "echo-args")
	c.ImageArgv = append(c.Argv, "{image}")
	got, err := c.Ask(background, Request{Image: []byte("x")})
	if err != nil {
		t.Fatal(err)
	}
	path := strings.TrimPrefix(got, "{image}|")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("%s should have been deleted, stat gave %v", path, err)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatalf("the working directory should have been deleted too")
	}
}

// A text-only tool must say so rather than answer a screenshot blindly, so the
// client can fall through to one that sees images.
func TestTextOnlyToolRefusesScreenshots(t *testing.T) {
	c := fakeTool(t, "echo-stdin")
	_, err := c.Ask(background, Request{Image: []byte("x")})
	if err == nil || !strings.Contains(err.Error(), "screenshots") {
		t.Fatalf("err = %v", err)
	}
}

func TestColourCodesAreStrippedFromTheAnswer(t *testing.T) {
	got, err := fakeTool(t, "coloured").Ask(background, Request{Text: "q"})
	if err != nil || got != "B" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestFailingToolReportsItsStderr(t *testing.T) {
	_, err := fakeTool(t, "fail").Ask(background, Request{Text: "q"})
	if err == nil || !strings.Contains(err.Error(), "not logged in") {
		t.Fatalf("err = %v", err)
	}
}

func TestSilentToolIsAFailure(t *testing.T) {
	_, err := fakeTool(t, "silent").Ask(background, Request{Text: "q"})
	if err == nil || !strings.Contains(err.Error(), "no answer") {
		t.Fatalf("err = %v", err)
	}
}

func TestHangingToolTimesOut(t *testing.T) {
	c := fakeTool(t, "hang")
	c.Timeout = 300 * time.Millisecond
	start := time.Now()
	_, err := c.Ask(background, Request{Text: "q"})
	if err == nil || !strings.Contains(err.Error(), "no answer within") {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("the time limit was not applied")
	}
}

func TestMissingToolSaysToUseItsFullPath(t *testing.T) {
	c := &Command{ProviderName: "ghost", Argv: []string{"cliplm-no-such-tool"}}
	_, err := c.Ask(background, Request{Text: "q"})
	if err == nil || !strings.Contains(err.Error(), "full path") {
		t.Fatalf("err = %v", err)
	}
}

// A terminal tool that is not installed must not stop a working one.
func TestClientFallsBackFromToolToHTTP(t *testing.T) {
	missing := &Command{ProviderName: "ghost", Argv: []string{"cliplm-no-such-tool"}}
	c := Client{Backends: []Backend{missing, server(t, 200, reply("4"))}}
	got, err := c.Ask(background, Request{Text: "2+2"})
	if err != nil || got != "4" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestEmptyCommandIsReported(t *testing.T) {
	_, err := (&Command{ProviderName: "blank"}).Ask(background, Request{Text: "q"})
	if err == nil {
		t.Fatal("want error")
	}
}

func TestComplaintPrefersTheLastLines(t *testing.T) {
	stderr := "loading model\nconnecting\nError: free usage limit reached"
	if got := complaint(stderr, ""); !strings.Contains(got, "free usage limit reached") {
		t.Fatalf("got %q", got)
	}
	// Some tools put the reason on standard output instead.
	if got := complaint("", "Error: not logged in"); !strings.Contains(got, "not logged in") {
		t.Fatalf("got %q", got)
	}
	if got := complaint("", ""); got != "no output" {
		t.Fatalf("got %q", got)
	}
}

// On Windows the AI tools are installed as .cmd shims, which Windows runs
// through cmd.exe. These tests pin which tools that applies to; they run the
// same way on every operating system so no platform goes unchecked.
func TestOnlyWindowsShimsRewriteArguments(t *testing.T) {
	cases := []struct {
		goos, bin string
		want      bool
	}{
		{"windows", `C:\Users\me\AppData\Roaming\npm\claude.cmd`, true},
		{"windows", `C:\tools\opencode.CMD`, true}, // the extension may be in capitals
		{"windows", `C:\tools\agy.bat`, true},
		{"windows", `C:\Program Files\codex\codex.exe`, false},
		{"linux", "/usr/bin/claude", false},
		{"darwin", "/opt/homebrew/bin/claude", false},
		// A file merely called .cmd is harmless anywhere but Windows.
		{"linux", "/home/me/bin/claude.cmd", false},
	}
	for _, c := range cases {
		if got := rewritesArguments(c.goos, c.bin); got != c.want {
			t.Errorf("rewritesArguments(%q, %q) = %v, want %v", c.goos, c.bin, got, c.want)
		}
	}
}

// shimPath writes a .cmd file that forwards to this test binary, the way the
// shims npm installs for claude and opencode forward to node. On Windows it is
// a real batch file, so the test goes through cmd.exe exactly as a user's tool
// would; elsewhere it is the equivalent shell script.
func shimPath(t *testing.T) string {
	t.Helper()
	shim := filepath.Join(t.TempDir(), "faketool.cmd")
	script := "#!/bin/sh\nexec \"" + os.Args[0] + "\" \"$@\"\n"
	if runtime.GOOS == "windows" {
		script = "@echo off\r\n\"" + os.Args[0] + "\" %*\r\n"
	}
	if err := os.WriteFile(shim, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return shim
}

func shimTool(t *testing.T, mode string, argv ...string) *Command {
	t.Helper()
	t.Setenv("CLIPLM_FAKE_TOOL", mode)
	args := append([]string{shimPath(t), "-test.run=TestFakeTool", "--"}, argv...)
	return &Command{ProviderName: "fake", Argv: args, Timeout: 10 * time.Second, goos: "windows"}
}

// cmd.exe substitutes every %VAR% it recognises in a batch file's arguments,
// so a question mentioning one would reach the model altered, and the value
// of that variable would leak into the prompt. Standard input is untouched.
func TestWindowsShimGetsThePromptOnStandardInput(t *testing.T) {
	const question = "Why does %PATH% matter and what is %USERNAME% for?"
	got, err := shimTool(t, "echo-stdin", "-p", "{prompt}").Ask(background, Request{Text: question})
	if err != nil {
		t.Fatal(err)
	}
	if got != question {
		t.Errorf("the question reached the tool altered:\n got %q\nwant %q", got, question)
	}
}

func TestWindowsShimDropsThePromptArgument(t *testing.T) {
	got, err := shimTool(t, "echo-args", "-p", "{prompt}").Ask(background, Request{Text: "hello"})
	if err != nil || got != "-p" {
		t.Fatalf("got %q, %v; want the {prompt} argument left out", got, err)
	}
}
