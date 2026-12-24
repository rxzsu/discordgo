package discordgo

import "github.com/rxzsu/discordgo/v2/rest"

// REST returns a v2 standalone REST sub-client sharing the session's token,
// HTTP client, rate limiter, and JSON hooks.
func (s *Session) REST() *rest.Client {
	return &rest.Client{
		Token:       s.Token,
		UserAgent:   s.UserAgent,
		HTTPClient:  s.Client,
		Ratelimiter: s.Ratelimiter,
		MaxRetries:  s.MaxRestRetries,
		Marshal:     Marshal,
		Unmarshal:   Unmarshal,
	}
}
