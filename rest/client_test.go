package rest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientDo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bot test" {
			t.Fatalf("missing auth header: %q", r.Header.Get("Authorization"))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := NewClient("Bot test")
	c.HTTPClient = srv.Client()

	body, err := c.Do(context.Background(), http.MethodGet, srv.URL+"/users/@me", nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"ok":true}` {
		t.Fatalf("got %q, want %q", string(body), `{"ok":true}`)
	}
}

func TestClientDoStatusErrorNoRetryOn4xx(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"code":50013,"message":"Missing Permissions"}`))
	}))
	defer srv.Close()

	c := NewClient("Bot test")
	c.HTTPClient = srv.Client()

	_, err := c.Do(context.Background(), http.MethodGet, srv.URL+"/channels/1", nil)
	if err == nil {
		t.Fatal("expected error on 403, got nil")
	}
	var statusErr *StatusError
	if !errors.As(err, &statusErr) {
		t.Fatalf("expected *StatusError, got %T: %v", err, err)
	}
	if statusErr.StatusCode != http.StatusForbidden {
		t.Fatalf("got status %d, want %d", statusErr.StatusCode, http.StatusForbidden)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 attempt on 403, got %d", hits.Load())
	}
}

func TestClientDoRetry429(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.Header().Set("Retry-After", "0.01")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"retry_after":0.01}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := NewClient("Bot test")
	c.HTTPClient = srv.Client()

	body, err := c.Do(context.Background(), http.MethodGet, srv.URL+"/messages", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(body) != `{"ok":true}` {
		t.Fatalf("got %q, want %q", string(body), `{"ok":true}`)
	}
	if hits.Load() != 2 {
		t.Fatalf("expected 2 attempts, got %d", hits.Load())
	}
}

func TestClientDoRetry5xx(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) <= 2 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"recovered":true}`))
	}))
	defer srv.Close()

	c := NewClient("Bot test")
	c.HTTPClient = srv.Client()
	c.MaxRetries = 2

	body, err := c.Do(context.Background(), http.MethodGet, srv.URL+"/status", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(body) != `{"recovered":true}` {
		t.Fatalf("got %q, want %q", string(body), `{"recovered":true}`)
	}
	if hits.Load() != 3 {
		t.Fatalf("expected 3 attempts, got %d", hits.Load())
	}
}

func TestClientDoContextCancelDuringRetry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "10")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	c := NewClient("Bot test")
	c.HTTPClient = srv.Client()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	_, err := c.Do(ctx, http.MethodGet, srv.URL+"/slow", nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}
}

func TestClientDoCustomMarshal(t *testing.T) {
	var called atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("unexpected content-type: %q", r.Header.Get("Content-Type"))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	c := NewClient("Bot test")
	c.HTTPClient = srv.Client()
	c.Marshal = func(v any) ([]byte, error) {
		called.Store(true)
		return json.Marshal(v)
	}

	if _, err := c.Do(context.Background(), http.MethodPost, srv.URL+"/items", map[string]string{"a": "b"}); err != nil {
		t.Fatal(err)
	}
	if !called.Load() {
		t.Fatal("expected custom Marshal hook to be called")
	}
}

func TestBucketKey(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{
			in:   "https://discord.com/api/v10/channels/123456/messages?limit=50&after=999",
			want: "https://discord.com/api/v10/channels/123456/messages",
		},
		{
			in:   "https://discord.com/api/v10/channels/123456/messages/789012",
			want: "https://discord.com/api/v10/channels/123456/messages/:id",
		},
		{
			in:   "https://discord.com/api/v10/guilds/111/members/222",
			want: "https://discord.com/api/v10/guilds/111/members/:id",
		},
		{
			in:   "https://discord.com/api/v10/webhooks/111/tok_abc/messages/222",
			want: "https://discord.com/api/v10/webhooks/111/tok_abc/messages/:id",
		},
		{
			in:   "https://discord.com/api/v10/users/@me",
			want: "https://discord.com/api/v10/users/@me",
		},
	}
	for _, tc := range tests {
		if got := BucketKey(tc.in); got != tc.want {
			t.Errorf("BucketKey(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
