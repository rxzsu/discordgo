package rest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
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
