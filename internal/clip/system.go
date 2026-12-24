package clip

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"golang.design/x/clipboard"
	// Decoders for image.Decode in toPNG.
	_ "golang.org/x/image/webp"
	_ "image/jpeg"
)

// HoldArg is the hidden argument that makes cliplm act as a clipboard holder.
const HoldArg = "__hold-clipboard"

// System is the operating system's clipboard.
type System struct{}

// otherImageFormats are image encodings some apps copy instead of PNG. The
// library only converts PNG on Wayland, so we read these raw and convert.
var otherImageFormats = []clipboard.Format{
	clipboard.Register("image/jpeg"),
	clipboard.Register("image/webp"),
}

func (System) ReadImage(ctx context.Context) ([]byte, error) {
	if err := clipboard.Init(); err != nil {
		return nil, err
	}
	b, err := clipboard.Read(ctx, clipboard.FmtImage)
	if err == nil {
		return b, nil
	}
	if !errors.Is(err, clipboard.ErrNoData) {
		return nil, err
	}
	for _, f := range otherImageFormats {
		raw, err := clipboard.Read(ctx, f)
		if err != nil {
			continue // not offered in this format
		}
		return toPNG(raw)
	}
	return nil, ErrNoData
}

// toPNG converts JPEG or WebP bytes to PNG.
func toPNG(raw []byte) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("copied image could not be decoded: %w", err)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (System) ReadText(ctx context.Context) (string, error) {
	if err := clipboard.Init(); err != nil {
		return "", err
	}
	b, err := clipboard.Read(ctx, clipboard.FmtText)
	if errors.Is(err, clipboard.ErrNoData) {
		return "", ErrNoData
	}
	return string(b), err
}

// WriteText copies text. On Linux and the BSDs the copied data is served by the
// process that copied it, so a program that exits right after copying leaves
// the clipboard empty. There we start a detached holder that keeps serving the
// text until something else is copied. Windows and macOS keep the data
// themselves, so we write directly.
func (System) WriteText(ctx context.Context, text string) error {
	if keepsClipboardAfterExit(runtime.GOOS) {
		if err := clipboard.Init(); err != nil {
			return err
		}
		_, err := clipboard.Write(ctx, clipboard.FmtText, []byte(text))
		return err
	}
	return startHolder(text)
}

// keepsClipboardAfterExit reports whether the system keeps copied data once
// the program that copied it has exited. Windows and macOS hand the data to
// the system; Linux and the BSDs serve it from the copying process.
func keepsClipboardAfterExit(goos string) bool {
	return goos == "windows" || goos == "darwin"
}

func startHolder(text string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, HoldArg)
	cmd.Stdin = strings.NewReader(text)
	cmd.SysProcAttr = detachedAttr()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	// Wait until the holder confirms the text is on the clipboard.
	result := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(out).ReadString('\n')
		result <- strings.TrimSpace(line)
	}()
	select {
	case line := <-result:
		if line != "ok" {
			cmd.Process.Kill()
			return fmt.Errorf("clipboard holder failed: %q", line)
		}
		return nil // the holder keeps running on its own
	case <-time.After(5 * time.Second):
		cmd.Process.Kill()
		return errors.New("timed out waiting for the clipboard holder")
	}
}

// RunHolder is the holder process: read the text from stdin, put it on the
// clipboard, report "ok", then stay alive until something replaces it.
func RunHolder() int {
	text, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Println("error: " + err.Error())
		return 1
	}
	if err := clipboard.Init(); err != nil {
		fmt.Println("error: " + err.Error())
		return 1
	}
	replaced, err := clipboard.Write(context.Background(), clipboard.FmtText, text)
	if err != nil {
		fmt.Println("error: " + err.Error())
		return 1
	}
	fmt.Println("ok")
	os.Stdout.Close()
	if replaced != nil {
		<-replaced
	}
	return 0
}
