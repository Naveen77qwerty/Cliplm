// Package llm answers a question with whatever the user has: an
// OpenAI-compatible HTTP endpoint, or an AI tool installed in their terminal.
package llm

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Request is what the user wants answered. Set Text, Image (PNG bytes), or both.
type Request struct {
	System string
	Text   string
	Image  []byte
}

// Backend is one way of getting an answer.
type Backend interface {
	// Name identifies this backend in messages shown to the user.
	Name() string
	// Ask returns an answer, or an error if this backend cannot give one. It
	// applies its own time limit on top of ctx.
	Ask(ctx context.Context, req Request) (string, error)
}

// Client asks each backend in turn until one answers.
type Client struct {
	Backends []Backend
}

// Ask returns the first answer it gets. Any failure moves on to the next
// backend; if none answers, the error lists what each one said.
func (c *Client) Ask(ctx context.Context, req Request) (string, error) {
	if len(c.Backends) == 0 {
		return "", errors.New("no providers configured")
	}

	var failures []error
	for _, b := range c.Backends {
		answer, err := b.Ask(ctx, req)
		if err == nil {
			return answer, nil
		}
		failures = append(failures, fmt.Errorf("%s: %w", b.Name(), err))
		if ctx.Err() != nil { // the caller gave up; don't try the rest
			break
		}
	}
	return "", errors.Join(failures...)
}

func orDefault(d, fallback time.Duration) time.Duration {
	if d <= 0 {
		return fallback
	}
	return d
}
