package discordgo

import (
	"bytes"
	"compress/zlib"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/coder/websocket"
)

func BenchmarkMultipartPNG(b *testing.B) {
	content := make([]byte, 256<<10)
	payload := &MessageSend{Content: "Gift card"}
	for _, count := range []int{1, 3} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				files := make([]*File, count)
				for i := range files {
					files[i] = &File{Name: "gift-" + strconv.Itoa(i) + ".png", ContentType: "image/png", Reader: bytes.NewReader(content)}
				}
				if _, _, err := MultipartBodyWithJSON(payload, files); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkBucketIDFromURL(b *testing.B) {
	url := "https://discord.com/api/v9/channels/12345/messages?limit=50&after=999"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = BucketIDFromURL(url)
	}
}

func BenchmarkBucketIDFromURLSplitN(b *testing.B) {
	url := "https://discord.com/api/v9/channels/12345/messages?limit=50&after=999"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = strings.SplitN(url, "?", 2)[0]
	}
}

func BenchmarkRequestPathNoOpts(b *testing.B) {
	// Measures the fixed per-request overhead of building and executing
	// a REST request against a stub transport.
	s, _ := New("Bot benchmark-token")
	s.Client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{},
			Body:       http.NoBody,
			Request:    r,
		}, nil
	})}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := s.RequestWithBucketID("GET", "https://discord.com/api/v9/users/123", nil, "")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRequestPathWithBody(b *testing.B) {
	// A GET request whose stubbed response carries rate-limit headers and an
	// ~8 KiB JSON body with a matching Content-Length — the realistic shape
	// of a Discord REST response (header parsing plus body download).
	body := []byte(`{"content":"` + strings.Repeat("x", 8192) + `"}`)
	s, _ := New("Bot benchmark-token")
	s.Client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		h := http.Header{}
		h.Set("X-RateLimit-Remaining", "5")
		h.Set("X-RateLimit-Reset", "1700000000.000")
		h.Set("Date", "Mon, 02 Jan 2006 15:04:05 GMT")
		return &http.Response{
			StatusCode:    http.StatusOK,
			Status:        "200 OK",
			Header:        h,
			Body:          io.NopCloser(bytes.NewReader(body)),
			ContentLength: int64(len(body)),
			Request:       r,
		}, nil
	})}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := s.RequestWithBucketID("GET", "https://discord.com/api/v9/users/123", nil, "")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOnEventDispatch(b *testing.B) {
	s, _ := New("Bot benchmark-token")
	payload := []byte(`{"t":"MESSAGE_CREATE","s":1,"op":0,"d":{"id":"1","channel_id":"c","author":{"id":"u","username":"n"},"content":"hello world"}}`)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.onEvent(int(websocket.MessageText), payload)
	}
}

func BenchmarkStateMessageAdd(b *testing.B) {
	st := NewState()
	ch := &Channel{ID: "c1", Messages: []*Message{}}
	st.channelMap["c1"] = ch

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = st.MessageAdd(&Message{ID: string(rune('a' + i%26)), ChannelID: "c1"})
	}
}

func BenchmarkDispatchGoroutine(b *testing.B) {
	s, _ := New("Bot benchmark-token")
	s.AddHandler(func(s *Session, m *MessageCreate) {})
	s.SyncEvents = false

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.handle("__MESSAGE_CREATE__", &MessageCreate{})
	}
}

func BenchmarkDispatchWorkerPool(b *testing.B) {
	s, _ := New("Bot benchmark-token")
	s.AddHandler(func(s *Session, m *MessageCreate) {})
	s.DispatchWorkers = 64
	s.startDispatchWorkers()
	defer s.stopDispatchWorkers()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.handle("__MESSAGE_CREATE__", &MessageCreate{})
	}
}

func BenchmarkGetBucketSerial(b *testing.B) {
	r := NewRatelimiter()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r.GetBucket("https://discord.com/api/v9/channels/123/messages")
	}
}

func BenchmarkGetBucketConcurrent(b *testing.B) {
	r := NewRatelimiter()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			_ = r.GetBucket("https://discord.com/api/v9/channels/" + strconv.Itoa(i%128) + "/messages")
			i++
		}
	})
}

func BenchmarkOnEventCompressed(b *testing.B) {
	s, _ := New("Bot benchmark-token")
	payload := []byte(`{"t":"MESSAGE_CREATE","s":1,"op":0,"d":{"id":"1","channel_id":"c","author":{"id":"u","username":"n"},"content":"hello world"}}`)

	var raw bytes.Buffer
	w := zlib.NewWriter(&raw)
	_, _ = w.Write(payload)
	_ = w.Close()
	compressed := raw.Bytes()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.onEvent(int(websocket.MessageBinary), compressed)
	}
}

func BenchmarkOnEventLarge(b *testing.B) {
	s, _ := New("Bot benchmark-token")
	bigContent := strings.Repeat("x", 4096)
	payload := []byte(`{"t":"MESSAGE_CREATE","s":1,"op":0,"d":{"id":"1","channel_id":"c","author":{"id":"u","username":"n"},"content":"` + bigContent + `"}}`)

	b.ReportAllocs()
	b.SetBytes(int64(len(payload)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.onEvent(int(websocket.MessageText), payload)
	}
}

func BenchmarkStateVoiceStateLookup(b *testing.B) {
	// O(1) indexed lookup after GuildAdd indexed 10k voice states: the old
	// implementation scanned guild.VoiceStates linearly on every lookup.
	st := NewState()
	g := &Guild{ID: "g1"}
	for i := 0; i < 10000; i++ {
		g.VoiceStates = append(g.VoiceStates, &VoiceState{GuildID: "g1", UserID: "u" + strconv.Itoa(i), ChannelID: "c"})
	}
	if err := st.GuildAdd(g); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.VoiceState("g1", "u5000"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkStateMessageCreatePath(b *testing.B) {
	// MessageAdd with a fresh channel and unique message IDs: append plus
	// MaxMessageCount eviction, the shape of a real MESSAGE_CREATE under
	// state tracking.
	st := NewState()
	if err := st.GuildAdd(&Guild{ID: "g1", Channels: []*Channel{{ID: "c1", GuildID: "g1", Messages: []*Message{}}}}); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = st.MessageAdd(&Message{ID: strconv.Itoa(i), ChannelID: "c1"})
	}
}
