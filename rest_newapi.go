package discordgo

import (
	"bytes"
	"net/http"
)

// ChannelVoiceStatusSet sets the voice status of a voice channel.
// Pass an empty status to clear it.
func (s *Session) ChannelVoiceStatusSet(channelID, status string, options ...RequestOption) error {
	endpoint := EndpointChannel(channelID) + "/voice-status"
	_, err := s.RequestWithBucketID(http.MethodPut, endpoint, struct {
		Status string `json:"status"`
	}{Status: status}, endpoint, options...)
	return err
}

// SendSoundboardSoundParams holds the payload for ChannelSendSoundboardSound.
type SendSoundboardSoundParams struct {
	SoundID       string `json:"sound_id"`
	SourceGuildID string `json:"source_guild_id,omitempty"`
}

// ChannelSendSoundboardSound plays a soundboard sound in a voice channel.
func (s *Session) ChannelSendSoundboardSound(channelID string, params *SendSoundboardSoundParams, options ...RequestOption) error {
	endpoint := EndpointChannel(channelID) + "/send-soundboard-sound"
	_, err := s.RequestWithBucketID(http.MethodPost, endpoint, params, endpoint, options...)
	return err
}

// SendPNG sends an in-memory PNG byte slice to channelID without requiring
// manual File/bytes.NewReader boilerplate.
func (s *Session) SendPNG(channelID, filename string, png []byte, options ...RequestOption) (*Message, error) {
	return s.ChannelMessageSendComplex(channelID, &MessageSend{
		Files: []*File{
			{
				Name:        filename,
				ContentType: "image/png",
				Reader:      bytes.NewReader(png),
			},
		},
	}, options...)
}

// UpsertMessage edits messageID in channelID, or creates a new message if
// messageID is empty or Discord returns 404 Not Found.
func (s *Session) UpsertMessage(channelID, messageID string, data *MessageSend, options ...RequestOption) (*Message, error) {
	if messageID == "" {
		return s.ChannelMessageSendComplex(channelID, data, options...)
	}
	edit := &MessageEdit{
		Channel:         channelID,
		ID:              messageID,
		AllowedMentions: data.AllowedMentions,
	}
	if data.Content != "" {
		content := data.Content
		edit.Content = &content
	}
	if data.Embeds != nil {
		embeds := data.Embeds
		edit.Embeds = &embeds
	}
	if data.Components != nil {
		components := data.Components
		edit.Components = &components
	}
	msg, err := s.ChannelMessageEditComplex(edit, options...)
	if err != nil {
		if restErr, ok := err.(*RESTError); ok && restErr.Response != nil && restErr.Response.StatusCode == http.StatusNotFound {
			return s.ChannelMessageSendComplex(channelID, data, options...)
		}
		return nil, err
	}
	return msg, nil
}
