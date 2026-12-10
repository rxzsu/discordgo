package router

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/rxzsu/discordgo/v2"
)

type ctxKey struct{}

// Params returns the route parameters extracted from a parameterized CustomID
// (e.g. "ticket:pay:{channelID}").
func Params(ctx context.Context) map[string]string {
	if ctx == nil {
		return nil
	}
	m, _ := ctx.Value(ctxKey{}).(map[string]string)
	return m
}

// Param returns a single route parameter from ctx, or "" if not present.
func Param(ctx context.Context, name string) string {
	return Params(ctx)[name]
}

// matchPattern matches a pattern like "ticket:pay:{channelID}" or a plain
// prefix like "btn:" against id.
func matchPattern(pattern, id string) (map[string]string, bool) {
	if !strings.Contains(pattern, "{") {
		return nil, strings.HasPrefix(id, pattern)
	}
	pParts := strings.Split(pattern, ":")
	iParts := strings.Split(id, ":")
	if len(pParts) != len(iParts) {
		return nil, false
	}
	var params map[string]string
	for idx, pp := range pParts {
		if strings.HasPrefix(pp, "{") && strings.HasSuffix(pp, "}") && len(pp) > 2 {
			if params == nil {
				params = make(map[string]string, 2)
			}
			params[pp[1:len(pp)-1]] = iParts[idx]
		} else if pp != iParts[idx] {
			return nil, false
		}
	}
	return params, true
}

// AutoDefer returns a Middleware that automatically sends a deferred
// interaction response if the wrapped handler does not finish within delay.
func AutoDefer(delay time.Duration, ephemeral bool) Middleware {
	if delay <= 0 {
		delay = 1500 * time.Millisecond
	}
	return func(next HandlerFunc) HandlerFunc {
		return func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			done := make(chan struct{})
			var once sync.Once
			timer := time.AfterFunc(delay, func() {
				once.Do(func() {
					if s == nil || i == nil || i.Interaction == nil {
						return
					}
					var flags discordgo.MessageFlags
					if ephemeral {
						flags = discordgo.MessageFlagsEphemeral
					}
					_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
						Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
						Data: &discordgo.InteractionResponseData{Flags: flags},
					})
				})
			})
			defer func() {
				timer.Stop()
				close(done)
			}()
			next(s, i)
		}
	}
}
