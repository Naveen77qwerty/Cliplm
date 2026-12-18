package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Naveen77qwerty/cliplm/internal/clip"
	"github.com/Naveen77qwerty/cliplm/internal/llm"
)

type board struct {
	img      []byte
	imgErr   error
	text     string
	writeErr error
	written  string
}

func (b *board) ReadImage(context.Context) ([]byte, error) { return b.img, b.imgErr }
func (b *board) ReadText(context.Context) (string, error)  { return b.text, nil }
func (b *board) WriteText(_ context.Context, s string) error {
	b.written = s
	return b.writeErr
}

type asker struct {
	answer string
	err    error
	got    llm.Request
}

func (a *asker) Ask(_ context.Context, r llm.Request) (string, error) {
	a.got = r
	return a.answer, a.err
}

type note struct{ title, msg string }

func run(b *board, a *asker) (error, []note) {
	var notes []note
	app := App{
		Board: b, Asker: a, Prompt: "sys", MaxChars: 100,
		Notify: func(t, m string) { notes = append(notes, note{t, m}) },
	}
	return app.Run(context.Background()), notes
}

func TestSuccessCopiesAndNotifies(t *testing.T) {
	b := &board{imgErr: clip.ErrNoData, text: "What is 2+2?"}
	a := &asker{answer: "4"}
	err, notes := run(b, a)
	if err != nil || b.written != "4" || len(notes) != 1 || !strings.Contains(notes[0].title, "copied") {
		t.Fatalf("err=%v written=%q notes=%v", err, b.written, notes)
	}
	if a.got.Text != "What is 2+2?" || a.got.System != "sys" {
		t.Fatalf("request = %+v", a.got)
	}
}

func TestScreenshotIsSentAsImage(t *testing.T) {
	b := &board{img: []byte{9}}
	a := &asker{answer: "B"}
	if err, _ := run(b, a); err != nil || len(a.got.Image) != 1 || a.got.Text != "" {
		t.Fatalf("err=%v request=%+v", err, a.got)
	}
}

// Old bug: API errors only went to the terminal.
func TestAskFailureNotifies(t *testing.T) {
	b := &board{imgErr: clip.ErrNoData, text: "question here"}
	err, notes := run(b, &asker{err: errors.New("gemini: HTTP 500")})
	if err == nil || len(notes) != 1 || !strings.Contains(notes[0].msg, "HTTP 500") {
		t.Fatalf("err=%v notes=%v", err, notes)
	}
	if b.written != "" {
		t.Fatal("must not overwrite the clipboard when there is no answer")
	}
}

// Old bug: a failed copy still said "copied".
func TestCopyFailureDoesNotClaimCopied(t *testing.T) {
	b := &board{imgErr: clip.ErrNoData, text: "question here", writeErr: errors.New("no display")}
	err, notes := run(b, &asker{answer: "B"})
	if err == nil || len(notes) != 1 {
		t.Fatalf("err=%v notes=%v", err, notes)
	}
	n := notes[0]
	if !strings.Contains(n.title, "failed") || strings.Contains(n.title, "answer copied") || !strings.Contains(n.msg, "B") {
		t.Fatalf("note = %+v", n)
	}
}

func TestBadClipboardNotifiesAndSkipsTheModel(t *testing.T) {
	a := &asker{answer: "x"}
	err, notes := run(&board{imgErr: clip.ErrNoData, text: ""}, a)
	if err == nil || len(notes) != 1 || a.got.Text != "" {
		t.Fatalf("err=%v notes=%v asked=%+v", err, notes, a.got)
	}
}

func TestLongAnswerPreviewIsTrimmed(t *testing.T) {
	long := strings.Repeat("é", 1000)
	if p := preview(long); len([]rune(p)) != previewChars+3 || !strings.HasSuffix(p, "...") {
		t.Fatalf("preview has %d runes", len([]rune(p)))
	}
}
