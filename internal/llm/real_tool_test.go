package llm

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestRealTool checks this package against an AI tool that is really installed.
// It is skipped unless you ask for it, because it costs time and tokens:
//
//	CLIPLM_REAL_TOOL="claude -p {prompt}" go test ./internal/llm/ -run RealTool -v
func TestRealTool(t *testing.T) {
	spec := os.Getenv("CLIPLM_REAL_TOOL")
	if spec == "" {
		t.Skip("set CLIPLM_REAL_TOOL to the command to try, e.g. \"claude -p {prompt}\"")
	}
	c := &Command{ProviderName: "real", Argv: strings.Fields(spec), Timeout: 3 * time.Minute}
	got, err := c.Ask(background, Request{
		System: "Reply with only the answer, no explanation.",
		Text:   "What is 2+2?",
	})
	if err != nil {
		t.Fatalf("tool failed: %v", err)
	}
	t.Logf("answer: %q", got)
	if !strings.Contains(got, "4") {
		t.Fatalf("answer %q does not contain 4", got)
	}
}
