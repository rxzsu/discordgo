package discordgo

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newNewAPITestSession(t *testing.T, h http.Handler) (*Session, func()) {
	t.Helper()
	srv := httptest.NewServer(h)
	s, err := New("Bot test")
	if err != nil {
		srv.Close()
		t.Fatal(err)
	}
	base := srv.Client().Transport
	if base == nil {
		base = http.DefaultTransport
	}
	targetHost := strings.TrimPrefix(srv.URL, "http://")
	s.Client = &http.Client{
		Transport: featureTestTransport(func(r *http.Request) (*http.Response, error) {
			clone := r.Clone(r.Context())
			clone.URL.Scheme = "http"
			clone.URL.Host = targetHost
			clone.URL.Path = strings.TrimPrefix(clone.URL.Path, "/api/v"+APIVersion)
			return base.RoundTrip(clone)
		}),
	}
	return s, srv.Close
}

func TestNewDiscordAPIs(t *testing.T) {
	var got []string
	s, cleanup := newNewAPITestSession(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "PUT /channels/c1/voice-status":
			w.WriteHeader(http.StatusNoContent)
		case "GET /applications/app1/emojis":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{{"id": "e1", "name": "wave"}}})
		case "GET /applications/app1/emojis/e1",
			"POST /applications/app1/emojis",
			"PATCH /applications/app1/emojis/e1":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "e1", "name": "wave"})
		case "DELETE /applications/app1/emojis/e1",
			"POST /channels/c1/send-soundboard-sound":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer cleanup()

	if err := s.ChannelVoiceStatusSet("c1", "chilling"); err != nil {
		t.Fatalf("ChannelVoiceStatusSet: %v", err)
	}
	emojis, err := s.ApplicationEmojis("app1")
	if err != nil || len(emojis) != 1 || emojis[0].ID != "e1" {
		t.Fatalf("ApplicationEmojis: %v, %+v", err, emojis)
	}
	if _, err := s.ApplicationEmoji("app1", "e1"); err != nil {
		t.Fatalf("ApplicationEmoji: %v", err)
	}
	if _, err := s.ApplicationEmojiCreate("app1", &EmojiParams{Name: "wave"}); err != nil {
		t.Fatalf("ApplicationEmojiCreate: %v", err)
	}
	if _, err := s.ApplicationEmojiEdit("app1", "e1", &EmojiParams{Name: "wave2"}); err != nil {
		t.Fatalf("ApplicationEmojiEdit: %v", err)
	}
	if err := s.ApplicationEmojiDelete("app1", "e1"); err != nil {
		t.Fatalf("ApplicationEmojiDelete: %v", err)
	}
	if err := s.ChannelSendSoundboardSound("c1", &SendSoundboardSoundParams{SoundID: "snd1"}); err != nil {
		t.Fatalf("ChannelSendSoundboardSound: %v", err)
	}
	if len(got) != 7 {
		t.Fatalf("expected 7 requests, got %d: %v", len(got), got)
	}
}
