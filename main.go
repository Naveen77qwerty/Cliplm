// Command cliplm sends your clipboard (text or a screenshot) to a language
// model and copies the answer back. Bind it to a key in your system settings.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"time"

	"github.com/gen2brain/beeep"

	"github.com/Naveen77qwerty/cliplm/internal/app"
	"github.com/Naveen77qwerty/cliplm/internal/clip"
	"github.com/Naveen77qwerty/cliplm/internal/config"
	"github.com/Naveen77qwerty/cliplm/internal/llm"
)

const usage = `cliplm: ask a language model about whatever is on your clipboard.

Usage:
  cliplm         read the clipboard, ask, copy the answer back
  cliplm init    create the config file
  cliplm help    show this text

Bind "cliplm" to a key in your system's keyboard shortcut settings.`

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case clip.HoldArg:
			return clip.RunHolder()
		case "init":
			return initConfig()
		case "help", "-h", "--help":
			fmt.Println(usage)
			return 0
		default:
			fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s\n", args[0], usage)
			return 2
		}
	}

	notify := func(title, message string) {
		fmt.Printf("%s\n%s\n", title, message)
		beeep.AppName = "Cliplm"
		if err := beeep.Notify(title, message, ""); err != nil {
			fmt.Fprintln(os.Stderr, "could not show notification:", err)
		}
	}

	path, err := config.Path()
	if err == nil {
		var cfg config.Config
		if cfg, err = config.Load(path); err == nil {
			return runApp(cfg, notify)
		}
	}
	notify("Cliplm: configuration problem", err.Error())
	return 1
}

func runApp(cfg config.Config, notify app.Notifier) int {
	backends, skipped := cfg.Resolve(os.Getenv, exec.LookPath)
	if len(backends) == 0 {
		msg := "no usable providers"
		if len(skipped) > 0 {
			msg += ": " + strings.Join(skipped, ", ")
		}
		notify("Cliplm: configuration problem", msg)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	a := app.App{
		Board:    clip.System{},
		Asker:    &llm.Client{Backends: backends},
		Notify:   notify,
		Prompt:   cfg.Prompt,
		MaxChars: cfg.MaxChars,
	}
	if err := a.Run(ctx); err != nil {
		return 1
	}
	return 0
}

func initConfig() int {
	path, err := config.Path()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := config.Write(path, config.Default()); err != nil {
		if os.IsExist(err) {
			fmt.Fprintf(os.Stderr, "%s already exists; not overwriting it\n", path)
		} else {
			fmt.Fprintln(os.Stderr, err)
		}
		return 1
	}
	fmt.Printf("Created %s\n\nAdd a key for at least one provider, either by setting the\nenvironment variable it names or by adding \"api_key\" to the file.\n", path)
	return 0
}
