// Package app is one cliplm run: read the clipboard, ask, copy the answer,
// and always tell the user what happened.
package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/Naveen77qwerty/cliplm/internal/clip"
	"github.com/Naveen77qwerty/cliplm/internal/llm"
)

// Asker answers a request. *llm.Client implements it.
type Asker interface {
	Ask(ctx context.Context, req llm.Request) (string, error)
}

// Notifier shows a desktop notification.
type Notifier func(title, message string)

// App holds everything a run needs.
type App struct {
	Board    clip.Board
	Asker    Asker
	Notify   Notifier
	Prompt   string
	MaxChars int
}

const previewChars = 300

// Run does one full cycle. Every outcome, success or failure, ends in a
// notification; the returned error is for the terminal and exit code.
func (a App) Run(ctx context.Context) error {
	content, err := clip.Read(ctx, a.Board, a.MaxChars)
	if err != nil {
		a.Notify("Cliplm: nothing to send", err.Error())
		return err
	}

	answer, err := a.Asker.Ask(ctx, llm.Request{System: a.Prompt, Text: content.Text, Image: content.Image})
	if err != nil {
		a.Notify("Cliplm: no answer", err.Error())
		return err
	}

	if err := a.Board.WriteText(ctx, answer); err != nil {
		// The answer is still worth showing; just don't claim it was copied.
		a.Notify("Cliplm: answer ready, but copying failed", preview(answer)+"\n\n"+err.Error())
		return fmt.Errorf("copying answer: %w", err)
	}
	a.Notify("Cliplm: answer copied", preview(answer))
	return nil
}

func preview(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= previewChars {
		return string(r)
	}
	return string(r[:previewChars]) + "..."
}
