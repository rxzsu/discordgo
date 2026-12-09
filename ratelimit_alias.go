package discordgo

import "github.com/rxzsu/discordgo/ratelimit"

type (
	RateLimiter = ratelimit.RateLimiter
	Bucket      = ratelimit.Bucket
)

func NewRatelimiter() *RateLimiter {
	return ratelimit.NewRatelimiter()
}
