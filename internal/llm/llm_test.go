package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func reply(content string) string {
	b, _ := json.Marshal(map[string]any{
		"choices": []any{map[string]any{
			"finish_reason": "stop",
			"message":       map[string]any{"content": content},
		}},
	})
	return string(b)
}

func server(t *testing.T, status int, body string, hits *int) Provider {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			*hits++
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return Provider{Name: s.URL, BaseURL: s.URL, Model: "m"}
}

func TestAskReturnsFirstAnswer(t *testing.T) {
	c := Client{Providers: []Provider{server(t, 200, reply("  B \n"), nil)}}
	got, err := c.Ask(context.Background(), Request{Text: "q"})
	if err != nil || got != "B" {
		t.Fatalf("got %q, %v", got, err)
	}
}

// Old bug: a blocked/empty reply crashed and skipped the fallback.
func TestEmptyAnswerFallsBack(t *testing.T) {
	empty := `{"choices":[{"finish_reason":"content_filter","message":{"content":""}}]}`
	c := Client{Providers: []Provider{
		server(t, 200, empty, nil),
		server(t, 200, reply("A"), nil),
	}}
	got, err := c.Ask(context.Background(), Request{Text: "q"})
	if err != nil || got != "A" {
		t.Fatalf("got %q, %v", got, err)
	}
}

// Old bug: only errors containing "429" fell back; a 500 or a network error did not.
func TestAnyFailureFallsBack(t *testing.T) {
	dead := httptest.NewServer(nil)
	deadProvider := Provider{Name: "dead", BaseURL: dead.URL}
	dead.Close()

	for name, first := range map[string]Provider{
		"429":     server(t, 429, "slow down", nil),
		"500":     server(t, 500, "boom", nil),
		"garbage": server(t, 200, "<html>", nil),
		"network": deadProvider,
	} {
		t.Run(name, func(t *testing.T) {
			c := Client{Providers: []Provider{first, server(t, 200, reply("ok"), nil)}}
			got, err := c.Ask(context.Background(), Request{Text: "q"})
			if err != nil || got != "ok" {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

// Old bug: "429" anywhere in an error counted as a quota error. Now the status
// code decides nothing special: a successful answer is never discarded.
func TestAnswerContaining429IsKept(t *testing.T) {
	c := Client{Providers: []Provider{server(t, 200, reply("Option 429"), nil)}}
	got, err := c.Ask(context.Background(), Request{Text: "q"})
	if err != nil || got != "Option 429" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestAllFailuresAreListed(t *testing.T) {
	a := server(t, 500, "first broke", nil)
	b := server(t, 401, "second broke", nil)
	c := Client{Providers: []Provider{a, b}}
	_, err := c.Ask(context.Background(), Request{Text: "q"})
	if err == nil || !strings.Contains(err.Error(), "first broke") || !strings.Contains(err.Error(), "second broke") {
		t.Fatalf("error should mention both providers: %v", err)
	}
}

func TestSlowProviderTimesOutAndFallsBack(t *testing.T) {
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	t.Cleanup(slow.Close)
	t.Cleanup(func() { close(release) }) // runs first, so Close doesn't wait
	c := Client{
		Timeout: 100 * time.Millisecond,
		Providers: []Provider{
			{Name: "slow", BaseURL: slow.URL},
			server(t, 200, reply("fast"), nil),
		},
	}
	got, err := c.Ask(context.Background(), Request{Text: "q"})
	if err != nil || got != "fast" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestRequestShape(t *testing.T) {
	var gotAuth, gotPath string
	var gotBody map[string]any
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.Path
		json.NewDecoder(r.Body).Decode(&gotBody)
		w.Write([]byte(reply("x")))
	}))
	t.Cleanup(s.Close)

	c := Client{Providers: []Provider{{Name: "p", BaseURL: s.URL + "/v1/", APIKey: "k", Model: "mod"}}}
	if _, err := c.Ask(context.Background(), Request{System: "sys", Text: "hi", Image: []byte{1, 2, 3}}); err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer k" || gotPath != "/v1/chat/completions" || gotBody["model"] != "mod" {
		t.Fatalf("auth=%q path=%q body=%v", gotAuth, gotPath, gotBody)
	}
	msgs := gotBody["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("want system+user messages, got %d", len(msgs))
	}
	parts := msgs[1].(map[string]any)["content"].([]any)
	if len(parts) != 2 || !strings.Contains(parts[1].(map[string]any)["image_url"].(map[string]any)["url"].(string), "data:image/png;base64,AQID") {
		t.Fatalf("image part wrong: %v", parts)
	}
}

func TestNoKeyMeansNoAuthHeader(t *testing.T) {
	var gotAuth string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Write([]byte(reply("x")))
	}))
	t.Cleanup(s.Close)
	c := Client{Providers: []Provider{{Name: "local", BaseURL: s.URL}}}
	if _, err := c.Ask(context.Background(), Request{Text: "q"}); err != nil || gotAuth != "" {
		t.Fatalf("auth=%q err=%v", gotAuth, err)
	}
}

func TestContentAsParts(t *testing.T) {
	body := `{"choices":[{"message":{"content":[{"type":"text","text":"a"},{"type":"text","text":"b"}]}}]}`
	got, err := parseAnswer([]byte(body))
	if err != nil || got != "a\nb" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestNoProviders(t *testing.T) {
	if _, err := (&Client{}).Ask(context.Background(), Request{Text: "q"}); err == nil {
		t.Fatal("want error")
	}
}
