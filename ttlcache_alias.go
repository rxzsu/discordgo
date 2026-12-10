package discordgo

import "github.com/rxzsu/discordgo/v2/cache"

type (
	TTLCache[K comparable, V any]        = cache.TTLCache[K, V]
	TTLCacheOptions[K comparable, V any] = cache.TTLCacheOptions[K, V]
	TTLCacheMetrics                      = cache.TTLCacheMetrics
	TTLCacheEvictReason                  = cache.TTLCacheEvictReason
	TTLCacheLoaderPanicError             = cache.TTLCacheLoaderPanicError
)

var ErrTTLCacheLoaderPanicked = cache.ErrTTLCacheLoaderPanicked

func NewTTLCache[K comparable, V any](opts TTLCacheOptions[K, V]) *TTLCache[K, V] {
	return cache.NewTTLCache(opts)
}
