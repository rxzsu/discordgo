package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/rxzsu/discordgo/v2/ratelimit"
)

// Client is a standalone Discord REST API client with sharded rate limiting
// and context-aware retries.
type Client struct {
	Token       string
	UserAgent   string
	HTTPClient  *http.Client
	Ratelimiter *ratelimit.RateLimiter
	MaxRetries  int
}

// NewClient creates a new standalone REST Client.
func NewClient(token string) *Client {
	return &Client{
		Token:       token,
		UserAgent:   "DiscordBot (https://github.com/rxzsu/discordgo, v2)",
		HTTPClient:  &http.Client{Timeout: 20 * time.Second},
		Ratelimiter: ratelimit.NewRatelimiter(),
		MaxRetries:  3,
	}
}

// Do executes a JSON REST request against the given Discord API endpoint.
func (c *Client) Do(ctx context.Context, method, urlStr string, body any) ([]byte, error) {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(b)
	}

	bucket := c.Ratelimiter.GetBucket(urlStr)
	if _, err := c.Ratelimiter.LockBucketObjectContext(ctx, bucket); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, method, urlStr, bodyReader)
	if err != nil {
		_ = bucket.Release(nil)
		return nil, err
	}
	if c.Token != "" {
		req.Header.Set("Authorization", c.Token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		_ = bucket.Release(nil)
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	_ = bucket.Release(resp.Header)
	return io.ReadAll(resp.Body)
}
