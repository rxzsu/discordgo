package builders_test

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/rxzsu/discordgo/v2"
	"github.com/rxzsu/discordgo/v2/builders"
)

func TestComponentsV2InteractionResponseValidation(t *testing.T) {
	for _, test := range []struct {
		name    string
		kind    discordgo.InteractionResponseType
		modify  func(*discordgo.InteractionResponseData)
		wantErr string
	}{
		{"direct reply", discordgo.InteractionResponseChannelMessageWithSource, nil, ""},
		{"message update", discordgo.InteractionResponseUpdateMessage, nil, ""},
		{"deferred", discordgo.InteractionResponseDeferredChannelMessageWithSource, nil, "only support the ephemeral flag"},
		{"autocomplete", discordgo.InteractionApplicationCommandAutocompleteResult, nil, "unsupported for interaction response type"},
		{"content", discordgo.InteractionResponseChannelMessageWithSource, func(d *discordgo.InteractionResponseData) { d.Content = "legacy" }, "cannot include"},
		{"embeds", discordgo.InteractionResponseUpdateMessage, func(d *discordgo.InteractionResponseData) { d.Embeds = []*discordgo.MessageEmbed{{Title: "legacy"}} }, "cannot include"},
		{"tts", discordgo.InteractionResponseChannelMessageWithSource, func(d *discordgo.InteractionResponseData) { d.TTS = true }, "cannot include"},
		{"poll", discordgo.InteractionResponseChannelMessageWithSource, func(d *discordgo.InteractionResponseData) { d.Poll = &discordgo.Poll{} }, "cannot include"},
		{"without components", discordgo.InteractionResponseUpdateMessage, func(d *discordgo.InteractionResponseData) { d.Components = nil }, "at least one component"},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := &discordgo.InteractionResponseData{
				Components: []discordgo.MessageComponent{builders.NewTextDisplay("Hello")},
				Flags:      discordgo.MessageFlagsIsComponentsV2,
			}
			wantFlags := "32768"
			if test.kind == discordgo.InteractionResponseChannelMessageWithSource {
				data.Flags |= discordgo.MessageFlagsEphemeral
				wantFlags = "32832"
			}
			if test.modify != nil {
				test.modify(data)
			}
			body, err := discordgo.Marshal(discordgo.InteractionResponse{Type: test.kind, Data: data})
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("expected error containing %q, got %v", test.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var response struct {
				Type discordgo.InteractionResponseType
				Data map[string]json.RawMessage
			}
			if err := json.Unmarshal(body, &response); err != nil {
				t.Fatal(err)
			}
			if response.Type != test.kind || string(response.Data["flags"]) != wantFlags ||
				!strings.Contains(string(response.Data["components"]), "Hello") {
				t.Fatalf("invalid callback payload: %s", body)
			}
			for _, field := range []string{"content", "embeds", "tts", "poll"} {
				if _, exists := response.Data[field]; exists {
					t.Errorf("unexpected %q in %s", field, body)
				}
			}
		})
	}
}

func TestModalChoiceComponents(t *testing.T) {
	modal := builders.NewModal("survey", "Survey").
		AddLabel(builders.NewLabel("Plan").RadioGroup(builders.NewRadioGroup("plan").Required(false).
			AddOption(discordgo.ModalChoice{Value: "free", Label: "Free", Default: true}).
			AddOption(discordgo.ModalChoice{Value: "paid", Label: "Paid"}))).
		AddLabel(builders.NewLabel("Days").CheckboxGroup(builders.NewCheckboxGroup("days").Required(false).MinValues(0).
			AddOption(discordgo.ModalChoice{Value: "mon", Label: "Monday"}))).
		AddLabel(builders.NewLabel("Subscribe").Checkbox(builders.NewCheckbox("subscribe").Default(true))).Build()
	wire := marshalForWire(t, modal)
	var output struct {
		Data discordgo.ModalSubmitInteractionData `json:"data"`
	}
	if err := json.Unmarshal([]byte(wire), &output); err != nil {
		t.Fatal(err)
	}
	radio := output.Data.Components[0].(*discordgo.Label).Component.(*discordgo.RadioGroup)
	group := output.Data.Components[1].(*discordgo.Label).Component.(*discordgo.CheckboxGroup)
	checkbox := output.Data.Components[2].(*discordgo.Label).Component.(*discordgo.Checkbox)
	if radio.Required == nil || *radio.Required || len(radio.Options) != 2 || !radio.Options[0].Default ||
		group.MinValues == nil || *group.MinValues != 0 || len(group.Options) != 1 ||
		!checkbox.Default || checkbox.Value != nil {
		t.Fatalf("unexpected modal request: %s", wire)
	}

	const submitted = `{"type":5,"data":{"custom_id":"survey","components":[
		{"type":18,"component":{"type":21,"id":2,"custom_id":"plan","value":null}},
		{"type":18,"component":{"type":22,"id":4,"custom_id":"days","values":["mon"]}},
		{"type":18,"component":{"type":23,"id":6,"custom_id":"subscribe","value":false}},
		{"type":18,"component":{"type":21,"id":8,"custom_id":"second","value":"paid"}}
	]}}`
	var interaction discordgo.Interaction
	if err := json.Unmarshal([]byte(submitted), &interaction); err != nil {
		t.Fatal(err)
	}
	components := interaction.ModalSubmitData().Components
	radio = components[0].(*discordgo.Label).Component.(*discordgo.RadioGroup)
	group = components[1].(*discordgo.Label).Component.(*discordgo.CheckboxGroup)
	checkbox = components[2].(*discordgo.Label).Component.(*discordgo.Checkbox)
	selected := components[3].(*discordgo.Label).Component.(*discordgo.RadioGroup)
	if radio.Value != nil || !slices.Equal(group.Values, []string{"mon"}) || checkbox.Value == nil ||
		*checkbox.Value || selected.Value == nil || *selected.Value != "paid" {
		t.Fatalf("unexpected modal values: %+v %+v %+v %+v", radio, group, checkbox, selected)
	}
}

func TestUnknownComponentPreservesJSON(t *testing.T) {
	const component = `{"type":50,"future":{"content":"next"}}`
	var message discordgo.Message
	if err := json.Unmarshal([]byte(`{"components":[`+component+`,{"type":10,"content":"current"}]}`), &message); err != nil {
		t.Fatal(err)
	}
	if unknown, ok := message.Components[0].(*discordgo.UnknownComponent); !ok || unknown.Type() != 50 ||
		string(marshalForWire(t, unknown)) != component {
		t.Fatalf("unexpected unknown component: %#v", message.Components[0])
	}
	if _, ok := message.Components[1].(*discordgo.TextDisplay); !ok {
		t.Fatalf("unexpected known component: %#v", message.Components[1])
	}
	if _, err := discordgo.MessageComponentFromJSON([]byte(`{"missing":"type"}`)); err == nil {
		t.Fatal("accepted component without type")
	}
}

func TestMessageBuilderComponentsV2Wire(t *testing.T) {
	section := builders.NewSection(builders.NewLinkButton("Guide", "https://example.com").Build()).AddText("Read the guide").Build()
	gallery := builders.NewMediaGallery().AddItem(discordgo.MediaGalleryItem{Media: discordgo.UnfurledMediaItem{URL: "https://example.com/image.png"}}).Build()
	container := builders.NewContainer().AccentColor(0).AddComponent(section).AddComponent(gallery).Build()
	builder := builders.NewMessage().ComponentsV2().Flags(discordgo.MessageFlagsSuppressNotifications).AddComponent(container)
	data := builder.Build()
	var payload map[string]json.RawMessage
	if err := json.Unmarshal([]byte(marshalForWire(t, data)), &payload); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"content", "embeds", "sticker_ids", "poll"} {
		if _, ok := payload[key]; ok {
			t.Errorf("unexpected legacy field %s in Components V2 payload", key)
		}
	}
	if data.Flags != discordgo.MessageFlagsIsComponentsV2|discordgo.MessageFlagsSuppressNotifications || !json.Valid(payload["components"]) {
		t.Fatalf("unexpected Components V2 payload: %v", payload)
	}
	if _, err := discordgo.Marshal(builder.Content("legacy content").Build()); err == nil {
		t.Fatal("expected validation error for legacy content")
	}
}

func TestMessageNonceWire(t *testing.T) {
	var payload map[string]json.RawMessage
	if err := json.Unmarshal([]byte(marshalForWire(t, builders.NewMessage().Content("hello").Nonce("once", true).Build())), &payload); err != nil {
		t.Fatal(err)
	}
	if string(payload["nonce"]) != `"once"` || string(payload["enforce_nonce"]) != "true" {
		t.Fatalf("unexpected nonce fields: %v", payload)
	}
	const nonce = "9223372036854775807"
	var message discordgo.Message
	if err := json.Unmarshal([]byte(`{"nonce":`+nonce+`}`), &message); err != nil || string(message.Nonce) != nonce {
		t.Fatalf("nonce lost precision: %s (%v)", message.Nonce, err)
	}
}

func TestMessageNoncePersistsAcrossRESTRetry(t *testing.T) {
	session, err := discordgo.New("Bot test")
	if err != nil {
		t.Fatal(err)
	}
	var bodies []string
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		data, readErr := io.ReadAll(req.Body)
		if readErr != nil {
			return nil, readErr
		}
		bodies = append(bodies, string(data))
		status, body := http.StatusServiceUnavailable, `{}`
		if len(bodies) == 2 {
			status, body = http.StatusOK, `{"id":"123","nonce":"once"}`
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	message, err := builders.NewMessage().Content("hello").Nonce("once", true).Send(session, "321", discordgo.WithClient(client))
	if err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 2 || bodies[0] != bodies[1] || string(message.Nonce) != `"once"` {
		t.Fatalf("unexpected retry payloads %q and response nonce %s", bodies, message.Nonce)
	}
}

func marshalForWire(t *testing.T, v any) []byte {
	t.Helper()
	b, err := discordgo.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
