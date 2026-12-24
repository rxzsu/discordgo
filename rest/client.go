package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rxzsu/discordgo/v2/ratelimit"
)

// StatusError is returned by Client.Do when Discord responds with a non-2xx
// HTTP status code.
type StatusError struct {
	StatusCode int
	Method     string
	URL        string
	Body       []byte
}

func (e *StatusError) Error() string {
	if len(e.Body) > 0 {
		return fmt.Sprintf("discord REST %s %s: HTTP %d: %s", e.Method, e.URL, e.StatusCode, string(e.Body))
	}
	return fmt.Sprintf("discord REST %s %s: HTTP %d", e.Method, e.URL, e.StatusCode)
}

// Client is a standalone Discord REST API client with sharded rate limiting,
// context-aware retries, and pluggable JSON marshaling.
type Client struct {
	Token       string
	UserAgent   string
	HTTPClient  *http.Client
	Ratelimiter *ratelimit.RateLimiter
	MaxRetries  int
	// Marshal encodes non-nil request bodies. Defaults to encoding/json.Marshal.
	Marshal func(any) ([]byte, error)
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

// BucketKey returns a normalized rate-limit bucket key for a Discord REST URL.
// It strips query parameters and replaces non-major numeric snowflake segments
// with ":id" while preserving Discord's major parameters (channels/:id,
// guilds/:id, webhooks/:id/:token).
func BucketKey(urlStr string) string {
	if i := strings.IndexByte(urlStr, '?'); i >= 0 {
		urlStr = urlStr[:i]
	}

	// Fast path: if the URL has no "/<digits>" segment after a non-major
	// segment, return it without allocating.
	parts := strings.Split(urlStr, "/")
	changed := false
	for i := 1; i < len(parts); i++ {
		if !isAllDigits(parts[i]) {
			continue
		}
		prev := parts[i-1]
		if prev == "channels" || prev == "guilds" || prev == "webhooks" {
			continue
		}
		// Keep webhook token segment intact as part of webhooks/:id/:token?
		// Tokens are alphanumeric, so isAllDigits already leaves them alone.
		parts[i] = ":id"
		changed = true
	}
	if !changed {
		return urlStr
	}
	return strings.Join(parts, "/")
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Do executes a JSON REST request against the given Discord API endpoint.
//
// It acquires the endpoint's normalized rate-limit bucket (via BucketKey),
// honors context cancellation during rate-limit waits and retry backoffs,
// retries on 429 (Too Many Requests) and 5xx responses up to MaxRetries times,
// and returns a *StatusError for non-2xx responses.
func (c *Client) Do(ctx context.Context, method, urlStr string, body any) ([]byte, error) {
	return c.DoWithBucket(ctx, BucketKey(urlStr), method, urlStr, body)
}

// DoWithBucket executes a JSON REST request using an explicit rate-limit
// bucket key instead of the raw request URL.
func (c *Client) DoWithBucket(ctx context.Context, bucketKey, method, urlStr string, body any) ([]byte, error) {
	var payload []byte
	if body != nil {
		marshal := c.Marshal
		if marshal == nil {
			marshal = json.Marshal
		}
		b, err := marshal(body)
		if err != nil {
			return nil, err
		}
		payload = b
	}

	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	rl := c.Ratelimiter
	if rl == nil {
		rl = ratelimit.NewRatelimiter()
	}

	maxRetries := c.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}

	for attempt := 0; ; attempt++ {
		bucket := rl.GetBucket(bucketKey)
		if _, err := rl.LockBucketObjectContext(ctx, bucket); err != nil {
			return nil, err
		}

		var bodyReader io.Reader
		if payload != nil {
			bodyReader = bytes.NewReader(payload)
		}

		req, err := http.NewRequestWithContext(ctx, method, urlStr, bodyReader)
		if err != nil {
			_ = bucket.Release(nil)
			return nil, err
		}
		if c.Token != "" {
			req.Header.Set("Authorization", c.Token)
		}
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if c.UserAgent != "" {
			req.Header.Set("User-Agent", c.UserAgent)
		}

		resp, err := httpClient.Do(req)
		if err != nil {
			_ = bucket.Release(nil)
			return nil, err
		}

		respBody, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		_ = bucket.Release(resp.Header)
		if readErr != nil {
			return nil, readErr
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return respBody, nil
		}

		if attempt < maxRetries && (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500) {
			wait := retryDelay(resp, respBody, attempt)
			if err := sleepContext(ctx, wait); err != nil {
				return nil, err
			}
			continue
		}

		return nil, &StatusError{
			StatusCode: resp.StatusCode,
			Method:     method,
			URL:        urlStr,
			Body:       respBody,
		}
	}
}

func retryDelay(resp *http.Response, body []byte, attempt int) time.Duration {
	if resp.StatusCode == http.StatusTooManyRequests {
		if ra := resp.Header.Get("Retry-After"); ra != "" {
			if secs, err := strconv.ParseFloat(ra, 64); err == nil && secs > 0 {
				return time.Duration(secs * float64(time.Second))
			}
		}
		var rlBody struct {
			RetryAfter float64 `json:"retry_after"`
		}
		if len(body) > 0 && json.Unmarshal(body, &rlBody) == nil && rlBody.RetryAfter > 0 {
			return time.Duration(rlBody.RetryAfter * float64(time.Second))
		}
	}
	// Simple bounded exponential backoff: 250ms, 500ms, 1s, 2s... capped at 5s.
	d := 250 * time.Millisecond << attempt
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
