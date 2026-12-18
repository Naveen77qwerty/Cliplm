// Package clip reads the user's question from the clipboard and writes the
// answer back.
package clip

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ErrNoData means the clipboard holds nothing in the requested format.
var ErrNoData = errors.New("clipboard has no data in that format")

// Board is a clipboard. The real one is System; tests use a fake.
type Board interface {
	ReadImage(ctx context.Context) ([]byte, error) // PNG bytes
	ReadText(ctx context.Context) (string, error)
	WriteText(ctx context.Context, text string) error
}

// Content is what the user copied. Exactly one field is set.
type Content struct {
	Text  string
	Image []byte // PNG
}

const minChars = 3

// Read returns the clipboard's image if there is one, otherwise its text.
func Read(ctx context.Context, b Board, maxChars int) (Content, error) {
	img, err := b.ReadImage(ctx)
	switch {
	case err == nil && len(img) > 0:
		return Content{Image: img}, nil
	case err != nil && !errors.Is(err, ErrNoData):
		return Content{}, fmt.Errorf("reading clipboard image: %w", err)
	}

	text, err := b.ReadText(ctx)
	if err != nil && !errors.Is(err, ErrNoData) {
		return Content{}, fmt.Errorf("reading clipboard text: %w", err)
	}
	text = strings.TrimSpace(text)
	switch n := utf8.RuneCountInString(text); {
	case n == 0:
		return Content{}, errors.New("clipboard is empty")
	case n < minChars:
		return Content{}, fmt.Errorf("copied text is too short (%d characters, minimum %d)", n, minChars)
	case maxChars > 0 && n > maxChars:
		return Content{}, fmt.Errorf("copied text is too long (%d characters, maximum %d)", n, maxChars)
	}
	return Content{Text: text}, nil
}
