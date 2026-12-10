package discordgo

import "github.com/rxzsu/discordgo/v2/ratelimit"

type (
	RateLimiter = ratelimit.RateLimiter
	Bucket      = ratelimit.Bucket
)

func NewRatelimiter() *RateLimiter {
	return ratelimit.NewRatelimiter()
}
