package discordgo

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

func TestInteractionModalAndPNGEmbedREST(t *testing.T) {
	session, err := New("Bot test")
	if err != nil {
		t.Fatal(err)
	}
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	calls := 0
	session.Client = &http.Client{Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		path := "/interactions/123/button-token/callback"
		if calls == 2 {
			path = "/interactions/456/modal-token/callback"
		}
		if req.Method != http.MethodPost || !strings.HasSuffix(req.URL.Path, path) {
			t.Fatalf("unexpected request: %s %s", req.Method, req.URL.Path)
		}
		mediaType, params, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
		if err != nil {
			t.Fatal(err)
		}
		var payload struct {
			Type InteractionResponseType
			Data struct {
				CustomID   string `json:"custom_id"`
				Components []json.RawMessage
				Embeds     []MessageEmbed
				Flags      MessageFlags
			}
		}
		switch calls {
		case 1:
			if mediaType != "application/json" {
				t.Fatalf("modal content type: %s", mediaType)
			}
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload.Type != InteractionResponseModal || payload.Data.CustomID != "gift:amount" || len(payload.Data.Components) != 1 {
				t.Fatalf("unexpected modal payload: %+v", payload)
			}
		case 2:
			if mediaType != "multipart/form-data" {
				t.Fatalf("expected multipart, got %s", mediaType)
			}
			reader := multipart.NewReader(req.Body, params["boundary"])
			part, err := reader.NextPart()
			if err != nil || part.FormName() != "payload_json" {
				t.Fatalf("missing payload_json: %v", err)
			}
			if err := json.NewDecoder(part).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload.Type != InteractionResponseChannelMessageWithSource || payload.Data.Flags != MessageFlagsEphemeral ||
				len(payload.Data.Embeds) != 1 || payload.Data.Embeds[0].Image == nil ||
				payload.Data.Embeds[0].Image.URL != "attachment://gift.png" {
				t.Fatalf("unexpected embed payload: %+v", payload)
			}
			file, err := reader.NextPart()
			if err != nil || file.FormName() != "files[0]" || file.FileName() != "gift.png" || file.Header.Get("Content-Type") != "image/png" {
				t.Fatalf("missing PNG attachment: %v", err)
			}
			data, err := io.ReadAll(file)
			if err != nil || !bytes.Equal(data, pngData.Bytes()) {
				t.Fatalf("PNG changed during upload: %v", err)
			}
		default:
			t.Fatalf("unexpected request #%d", calls)
		}
		return &http.Response{StatusCode: http.StatusNoContent, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
	})}

	interaction := &Interaction{ID: "123", Token: "button-token"}
	if err := session.InteractionRespond(interaction, &InteractionResponse{
		Type: InteractionResponseModal,
		Data: &InteractionResponseData{Title: "Gift", CustomID: "gift:amount", Components: []MessageComponent{
			ActionsRow{Components: []MessageComponent{TextInput{CustomID: "amount", Label: "Amount", Style: TextInputShort}}},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := session.InteractionRespond(&Interaction{ID: "456", Token: "modal-token"}, &InteractionResponse{
		Type: InteractionResponseChannelMessageWithSource,
		Data: &InteractionResponseData{
			Flags:  MessageFlagsEphemeral,
			Embeds: []*MessageEmbed{{Image: &MessageEmbedImage{URL: "attachment://gift.png"}}},
			Files:  []*File{{Name: "gift.png", ContentType: "image/png", Reader: bytes.NewReader(pngData.Bytes())}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := session.InteractionRespond(interaction, nil); err == nil {
		t.Fatal("expected a missing response error")
	}
	if calls != 2 {
		t.Fatalf("sent %d HTTP requests, want 2", calls)
	}
}
