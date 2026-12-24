package sonic_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/rxzsu/discordgo/v2"
)

var messageCreatePayload = []byte(`{"t":"MESSAGE_CREATE","s":1,"op":0,"d":{"id":"1","channel_id":"c","guild_id":"g","author":{"id":"u","username":"n","discriminator":"1234","avatar":"abc"},"content":"hello world","timestamp":"2023-01-02T03:04:05.000000+00:00","edited_timestamp":null,"tts":false,"mention_everyone":false,"mentions":[],"mention_roles":[],"attachments":[],"embeds":[],"type":0,"member":{"roles":["1","2"],"joined_at":"2022-01-01T00:00:00.000000+00:00","deaf":false,"mute":false},"flags":0,"components":[]}}`)
var envelopePayload = []byte(`{"t":"MESSAGE_CREATE","s":1,"op":0,"d":{"id":"1","content":"` + strings.Repeat("x", 128) + `"}}`)

func BenchmarkUnmarshalMessage(b *testing.B) {
	b.Run("stdlib", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(messageCreatePayload)))
		for i := 0; i < b.N; i++ {
			var m discordgo.Message
			if err := json.Unmarshal(messageCreatePayload, &m); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("sonic", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(messageCreatePayload)))
		for i := 0; i < b.N; i++ {
			var m discordgo.Message
			if err := sonic.Unmarshal(messageCreatePayload, &m); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkMarshalMessage(b *testing.B) {
	var m discordgo.Message
	if err := json.Unmarshal(messageCreatePayload, &m); err != nil {
		b.Fatal(err)
	}
	b.Run("stdlib", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(messageCreatePayload)))
		for i := 0; i < b.N; i++ {
			if _, err := json.Marshal(&m); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("sonic", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(messageCreatePayload)))
		for i := 0; i < b.N; i++ {
			if _, err := sonic.Marshal(&m); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkUnmarshalEnvelope(b *testing.B) {
	b.Run("stdlib", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(envelopePayload)))
		for i := 0; i < b.N; i++ {
			var e discordgo.Event
			if err := json.Unmarshal(envelopePayload, &e); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("sonic", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(envelopePayload)))
		for i := 0; i < b.N; i++ {
			var e discordgo.Event
			if err := sonic.Unmarshal(envelopePayload, &e); err != nil {
				b.Fatal(err)
			}
		}
	})
}
