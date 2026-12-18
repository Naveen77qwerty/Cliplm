package clip

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fake struct {
	img  []byte
	imgE error
	text string
	txtE error
}

func (f fake) ReadImage(context.Context) ([]byte, error) { return f.img, f.imgE }
func (f fake) ReadText(context.Context) (string, error)  { return f.text, f.txtE }
func (f fake) WriteText(context.Context, string) error   { return nil }

var ctx = context.Background()

func TestImageWinsOverText(t *testing.T) {
	c, err := Read(ctx, fake{img: []byte{1}, text: "also text"}, 100)
	if err != nil || len(c.Image) != 1 || c.Text != "" {
		t.Fatalf("%+v, %v", c, err)
	}
}

func TestTextWhenNoImage(t *testing.T) {
	c, err := Read(ctx, fake{imgE: ErrNoData, text: "  what is a DFA?\n"}, 100)
	if err != nil || c.Text != "what is a DFA?" {
		t.Fatalf("%+v, %v", c, err)
	}
}

func TestValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		f    fake
		want string
	}{
		"empty":     {fake{imgE: ErrNoData, txtE: ErrNoData}, "empty"},
		"blank":     {fake{imgE: ErrNoData, text: " \n\t"}, "empty"},
		"too short": {fake{imgE: ErrNoData, text: "ab"}, "too short"},
		"too long":  {fake{imgE: ErrNoData, text: strings.Repeat("x", 101)}, "too long"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Read(ctx, tc.f, 100)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

// A real failure (not just "no image") must surface, not be treated as empty.
func TestRealErrorsSurface(t *testing.T) {
	boom := errors.New("no display")
	if _, err := Read(ctx, fake{imgE: boom}, 100); !errors.Is(err, boom) {
		t.Fatalf("image error lost: %v", err)
	}
	if _, err := Read(ctx, fake{imgE: ErrNoData, txtE: boom}, 100); !errors.Is(err, boom) {
		t.Fatalf("text error lost: %v", err)
	}
}

func TestMultibyteCountedAsCharacters(t *testing.T) {
	// 4 characters, 8 bytes: must not be rejected as too long for max 5.
	if _, err := Read(ctx, fake{imgE: ErrNoData, text: "αβγδ"}, 5); err != nil {
		t.Fatal(err)
	}
}
