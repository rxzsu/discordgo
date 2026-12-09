package discordgo

import "net/http"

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
