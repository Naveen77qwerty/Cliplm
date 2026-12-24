package clip

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// Old bug: a clipboard holding only a JPEG was sent to the model as garbage text.
func TestToPNGConvertsJPEG(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for x := 0; x < 8; x++ {
		for y := 0; y < 8; y++ {
			src.Set(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, src, nil); err != nil {
		t.Fatal(err)
	}

	out, err := toPNG(jpg.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	got, err := png.Decode(bytes.NewReader(out))
	if err != nil || got.Bounds().Dx() != 8 {
		t.Fatalf("not a valid 8px PNG: %v", err)
	}
}

func TestToPNGRejectsGarbage(t *testing.T) {
	if _, err := toPNG([]byte("not an image")); err == nil {
		t.Fatal("want error")
	}
}

// Which systems keep copied data after the program that copied it exits. On
// the others cliplm has to leave a holder process behind, so getting this
// list wrong loses the answer entirely.
func TestOnlyWindowsAndMacKeepTheClipboardAfterExit(t *testing.T) {
	for _, goos := range []string{"windows", "darwin"} {
		if !keepsClipboardAfterExit(goos) {
			t.Errorf("%s keeps the clipboard itself, so no holder is needed", goos)
		}
	}
	for _, goos := range []string{"linux", "freebsd", "openbsd", "netbsd"} {
		if keepsClipboardAfterExit(goos) {
			t.Errorf("%s serves the clipboard from the copying process, so it needs a holder", goos)
		}
	}
}
