package router

import "github.com/rxzsu/discordgo/v2"

// OptionReader provides typed, zero-boilerplate access to slash-command
// options by name with default fallbacks.
type OptionReader struct {
	opts map[string]*discordgo.ApplicationCommandInteractionDataOption
	data discordgo.ApplicationCommandInteractionData
}

// Options extracts an OptionReader from an InteractionCreate.
func Options(i *discordgo.InteractionCreate) *OptionReader {
	r := &OptionReader{
		opts: make(map[string]*discordgo.ApplicationCommandInteractionDataOption),
	}
	if i == nil || i.Interaction == nil {
		return r
	}
	r.data = i.ApplicationCommandData()
	for _, opt := range r.data.Options {
		r.opts[opt.Name] = opt
	}
	return r
}

// String returns the string option value or def if missing.
func (r *OptionReader) String(name, def string) string {
	if opt, ok := r.opts[name]; ok {
		return opt.StringValue()
	}
	return def
}

// Int returns the integer option value or def if missing.
func (r *OptionReader) Int(name string, def int64) int64 {
	if opt, ok := r.opts[name]; ok {
		return opt.IntValue()
	}
	return def
}

// Bool returns the boolean option value or def if missing.
func (r *OptionReader) Bool(name string, def bool) bool {
	if opt, ok := r.opts[name]; ok {
		return opt.BoolValue()
	}
	return def
}

// Float returns the float64 option value or def if missing.
func (r *OptionReader) Float(name string, def float64) float64 {
	if opt, ok := r.opts[name]; ok {
		return opt.FloatValue()
	}
	return def
}

// User returns the resolved *discordgo.User for a user option, or nil.
func (r *OptionReader) User(s *discordgo.Session, name string) *discordgo.User {
	if opt, ok := r.opts[name]; ok {
		return opt.UserValue(s)
	}
	return nil
}

// Channel returns the resolved *discordgo.Channel for a channel option, or nil.
func (r *OptionReader) Channel(s *discordgo.Session, name string) *discordgo.Channel {
	if opt, ok := r.opts[name]; ok {
		return opt.ChannelValue(s)
	}
	return nil
}

// Role returns the resolved *discordgo.Role for a role option, or nil.
func (r *OptionReader) Role(s *discordgo.Session, guildID, name string) *discordgo.Role {
	if opt, ok := r.opts[name]; ok {
		return opt.RoleValue(s, guildID)
	}
	return nil
}
