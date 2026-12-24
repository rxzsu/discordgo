// Discordgo - Discord bindings for Go
// Available at https://github.com/rxzsu/discordgo

// Copyright 2015-2016 Bruce Marriner <bruce@sqls.net>.  All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This file contains functions for interacting with the Discord REST/JSON API
// at the lowest level.

package discordgo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rxzsu/discordgo/v2/ratelimit"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// All error constants
var (
	ErrJSONUnmarshal           = errors.New("json unmarshal")
	ErrStatusOffline           = errors.New("You can't set your Status to offline")
	ErrVerificationLevelBounds = errors.New("VerificationLevel out of bounds, should be between 0 and 4")
	ErrPruneDaysBounds         = errors.New("the number of days should be more than or equal to 1")
	ErrGuildNoIcon             = errors.New("guild does not have an icon set")
	ErrGuildNoSplash           = errors.New("guild does not have a splash set")
	ErrUnauthorized            = errors.New("HTTP request was unauthorized. This could be because the provided token was not a bot token. Please add \"Bot \" to the start of your token. https://discord.com/developers/docs/reference#authentication-example-bot-token-authorization-header")
)

var (
	// Marshal defines function used to encode JSON payloads
	Marshal func(v interface{}) ([]byte, error) = json.Marshal
	// Unmarshal defines function used to decode JSON payloads
	Unmarshal func(src []byte, v interface{}) error = json.Unmarshal
)

// RESTError stores error information about a request with a bad response code.
// Message is not always present, there are cases where api calls can fail
// without returning a json message.
type RESTError struct {
	Request      *http.Request
	Response     *http.Response
	ResponseBody []byte

	Message *APIErrorMessage // Message may be nil.
}

// newRestError returns a new REST API error.
func newRestError(req *http.Request, resp *http.Response, body []byte) *RESTError {
	restErr := &RESTError{
		Request:      req,
		Response:     resp,
		ResponseBody: body,
	}

	// Attempt to decode the error and assume no message was provided if it fails
	var msg *APIErrorMessage
	err := Unmarshal(body, &msg)
	if err == nil {
		restErr.Message = msg
	}

	return restErr
}

// Error returns a Rest API Error with its status code and body.
func (r RESTError) Error() string {
	return "HTTP " + r.Response.Status + ", " + string(r.ResponseBody)
}

// Code returns the Discord API error code of the underlying error message,
// or 0 if the response body did not contain one.
// See: https://discord.com/developers/docs/topics/response-codes
func (r RESTError) Code() int {
	if r.Message != nil {
		return r.Message.Code
	}
	return 0
}

// RateLimitError is returned when a request exceeds a rate limit
// and ShouldRetryOnRateLimit is false. The request may be manually
// retried after waiting the duration specified by RetryAfter.
type RateLimitError struct {
	*RateLimit
}

// Error returns a rate limit error with rate limited endpoint and retry time.
func (e RateLimitError) Error() string {
	return "Rate limit exceeded on " + e.URL + ", retry after " + e.RetryAfter.String()
}

// RequestConfig is an HTTP request configuration.
type RequestConfig struct {
	Request                *http.Request
	ShouldRetryOnRateLimit bool
	MaxRestRetries         int
	MaxRateLimitRetries    int
	Client                 *http.Client

	// cancel is run by RequestWithLockedBucket once the request has
	// fully completed; set by WithTimeout to release its timer early.
	cancel  func()
	metrics *RESTRequestMetrics
}

// RESTRequestMetrics describes one completed RequestRaw or
// RequestWithLockedBucket operation, including its automatic retries.
// High-level JSON encoding/decoding outside these methods is not included.
type RESTRequestMetrics struct {
	Method string
	// StatusCode is the most recent HTTP response status, or 0 if none arrived.
	StatusCode int
	// Attempts counts calls to the HTTP client; Retries excludes the first.
	Attempts int
	Retries  int
	// RateLimits counts HTTP 429 responses, including ones not retried.
	RateLimits int
	// RateLimitWait is time spent acquiring permission for retries after 429,
	// including waits interrupted by the request context.
	RateLimitWait time.Duration
	// Duration includes request construction, bucket waits and all attempts.
	Duration time.Duration
	// Error is the final request error; a successful retry leaves it nil.
	Error error
}

var requestConfigPool = sync.Pool{
	New: func() any { return new(RequestConfig) },
}

// RequestOption is a function which mutates request configuration.
// It can be supplied as an argument to any REST method.
type RequestOption func(cfg *RequestConfig)

// WithClient changes the HTTP client used for the request.
func WithClient(client *http.Client) RequestOption {
	return func(cfg *RequestConfig) {
		if client != nil {
			cfg.Client = client
		}
	}
}

// WithRetryOnRatelimit controls whether session will retry the request on rate limit.
func WithRetryOnRatelimit(retry bool) RequestOption {
	return func(cfg *RequestConfig) {
		cfg.ShouldRetryOnRateLimit = retry
	}
}

// WithRestRetries changes maximum amount of retries if request fails.
func WithRestRetries(max int) RequestOption {
	return func(cfg *RequestConfig) {
		cfg.MaxRestRetries = max
	}
}

// WithRateLimitRetries sets the number of automatic retries after HTTP 429.
// The default is 10. Zero disables retries for this request.
func WithRateLimitRetries(max int) RequestOption {
	return func(cfg *RequestConfig) {
		cfg.MaxRateLimitRetries = max
	}
}

// WithHeader sets a header in the request.
func WithHeader(key, value string) RequestOption {
	return func(cfg *RequestConfig) {
		cfg.Request.Header.Set(key, value)
	}
}

// WithAuditLogReason changes audit log reason associated with the request.
func WithAuditLogReason(reason string) RequestOption {
	return WithHeader("X-Audit-Log-Reason", reason)
}

// WithLocale changes accepted locale of the request.
func WithLocale(locale Locale) RequestOption {
	return WithHeader("X-Discord-Locale", string(locale))
}

// WithContext changes context of the request.
func WithContext(ctx context.Context) RequestOption {
	return func(cfg *RequestConfig) {
		cfg.Request = cfg.Request.WithContext(ctx)
	}
}

// WithTimeout applies a timeout to the entire request, including bucket
// waits and retries; it aborts with a context error if not completed within d.
func WithTimeout(d time.Duration) RequestOption {
	return func(cfg *RequestConfig) {
		ctx, cancel := context.WithTimeout(cfg.Request.Context(), d)
		cfg.Request = cfg.Request.WithContext(ctx)
		// The context must stay alive for the lifetime of the in-flight
		// request, so cancel is deferred to the end of the request
		// instead of being called here (which would leak the timer).
		previousCancel := cfg.cancel
		cfg.cancel = func() {
			cancel()
			if previousCancel != nil {
				previousCancel()
			}
		}
	}
}

// WithQuery sets a query parameter on the request URL.
func WithQuery(key, value string) RequestOption {
	return func(cfg *RequestConfig) {
		q := cfg.Request.URL.Query()
		q.Set(key, value)
		cfg.Request.URL.RawQuery = q.Encode()
	}
}

// sleepCtx sleeps for d, or returns the context's error early if ctx is done.
func sleepCtx(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Request is the same as RequestWithBucketID but the bucket id is the same as the urlStr
func (s *Session) Request(method, urlStr string, data interface{}, options ...RequestOption) (response []byte, err error) {
	return s.RequestWithBucketID(method, urlStr, data, BucketIDFromURL(urlStr), options...)
}

// RequestWithBucketID makes a (GET/POST/...) Requests to Discord REST API with JSON data.
func (s *Session) RequestWithBucketID(method, urlStr string, data interface{}, bucketID string, options ...RequestOption) (response []byte, err error) {
	var body []byte
	if data != nil {
		body, err = Marshal(data)
		if err != nil {
			return
		}
	}

	return s.RequestRaw(method, urlStr, "application/json", body, bucketID, 0, options...)
}

// Canonical spellings of the request headers set on every REST call.
// Header.Set re-canonicalizes the key on every invocation; "authorization"
// as written is NOT canonical, so each request paid a scan plus an
// allocation of the corrected key. Indexing the header map directly with
// precomputed canonical keys is exactly equivalent.
var (
	canonAuthorization = http.CanonicalHeaderKey("Authorization")
	canonContentType   = http.CanonicalHeaderKey("Content-Type")
	canonUserAgent     = http.CanonicalHeaderKey("User-Agent")
)

// RequestRaw makes a (GET/POST/...) Requests to Discord REST API.
// Preferably use the other Request* methods but this lets you send JSON directly if that's what you have.
// Sequence is the sequence number, if it fails with a 502 it will
// retry with sequence+1 until it either succeeds or sequence >= session.MaxRestRetries
func (s *Session) RequestRaw(method, urlStr, contentType string, b []byte, bucketID string, sequence int, options ...RequestOption) (response []byte, err error) {
	if bucketID == "" {
		bucketID = BucketIDFromURL(urlStr)
	}
	return s.requestWithBucket(method, urlStr, contentType, b, s.Ratelimiter.GetBucket(bucketID), false, sequence, options...)
}

// RequestWithLockedBucket makes a request using a bucket that's already been locked
func (s *Session) RequestWithLockedBucket(method, urlStr, contentType string, b []byte, bucket *Bucket, sequence int, options ...RequestOption) (response []byte, err error) {
	return s.requestWithBucket(method, urlStr, contentType, b, bucket, true, sequence, options...)
}

func (s *Session) requestWithBucket(method, urlStr, contentType string, b []byte, bucket *Bucket, locked bool, sequence int, options ...RequestOption) (response []byte, err error) {
	var metrics *RESTRequestMetrics
	if observe := s.RequestObserver; observe != nil {
		started := time.Now()
		metrics = &RESTRequestMetrics{Method: method}
		defer func() {
			metrics.Duration = time.Since(started)
			metrics.Retries = max(0, metrics.Attempts-1)
			metrics.Error = err
			observe(*metrics)
		}()
	}
	if s.Debug {
		log.Printf("API REQUEST %8s :: %s\n", method, urlStr)
		log.Printf("API REQUEST  PAYLOAD :: [%s]\n", string(b))
	}

	// An empty payload is passed as a nil body: http.NewRequest then leaves
	// GetBody unset and the transport substitutes http.NoBody, which is what
	// wrapping an empty bytes.Buffer produced after its empty-buffer fast
	// path — minus the per-request Buffer and GetBody closure allocations.
	var reqBody io.Reader
	if len(b) > 0 {
		reqBody = bytes.NewBuffer(b)
	}
	req, err := http.NewRequest(method, urlStr, reqBody)
	if err != nil {
		if locked {
			_ = bucket.Release(nil)
		}
		return
	}

	// Pack fixed header values into a single slice (using 3-index slicing so
	// Header.Add cannot alias neighboring slots) to avoid 2-3 separate
	// []string allocations on every request.
	var hdrVals [3]string
	nHdr := 0
	if s.Token != "" {
		hdrVals[nHdr] = s.Token
		req.Header[canonAuthorization] = hdrVals[nHdr : nHdr+1 : nHdr+1]
		nHdr++
	}

	// Discord's API returns a 400 Bad Request is Content-Type is set, but the
	// request body is empty.
	if b != nil {
		hdrVals[nHdr] = contentType
		req.Header[canonContentType] = hdrVals[nHdr : nHdr+1 : nHdr+1]
		nHdr++
	}

	// TODO: Make a configurable static variable.
	hdrVals[nHdr] = s.UserAgent
	req.Header[canonUserAgent] = hdrVals[nHdr : nHdr+1 : nHdr+1]

	cfg := requestConfigPool.Get().(*RequestConfig)
	*cfg = RequestConfig{
		ShouldRetryOnRateLimit: s.ShouldRetryOnRateLimit,
		MaxRestRetries:         s.MaxRestRetries,
		MaxRateLimitRetries:    10,
		Client:                 s.Client,
		Request:                req,
		metrics:                metrics,
	}
	for _, opt := range options {
		opt(cfg)
	}
	if metrics != nil {
		metrics.Method = cfg.Request.Method
	}
	defer func() {
		if cfg.cancel != nil {
			cfg.cancel()
		}
		*cfg = RequestConfig{}
		requestConfigPool.Put(cfg)
	}()
	if !locked {
		if _, err = s.Ratelimiter.LockBucketObjectContext(cfg.Request.Context(), bucket); err != nil {
			return nil, err
		}
	}
	return s.requestWithConfig(cfg, bucket, sequence, 0, false)
}

// requestWithConfig reuses one configuration and deadline across all attempts.
// The bucket must be locked on entry; every return path releases it.
// retry marks attempts made after a consumed first attempt: every retry runs
// against a fresh deep copy of the original request so its body is restored.
func (s *Session) requestWithConfig(cfg *RequestConfig, bucket *Bucket, sequence, rateLimitRetries int, retry bool) (response []byte, err error) {
	req := cfg.Request
	if retry {
		req = cfg.Request.Clone(cfg.Request.Context())
		if req.GetBody != nil {
			req.Body, err = req.GetBody()
			if err != nil {
				_ = bucket.Release(nil)
				return nil, err
			}
		}
	}
	if s.Debug {
		for k, v := range req.Header {
			log.Printf("API REQUEST   HEADER :: [%s] = %+v\n", k, v)
		}
	}

	if cfg.metrics != nil {
		cfg.metrics.Attempts++
	}
	resp, err := cfg.Client.Do(req)
	if cfg.metrics != nil && resp != nil {
		cfg.metrics.StatusCode = resp.StatusCode
		if resp.StatusCode == http.StatusTooManyRequests {
			cfg.metrics.RateLimits++
		}
	}
	if err != nil {
		_ = bucket.Release(nil)
		return
	}
	closed := false
	closeResponse := func() {
		if closed {
			return
		}
		closed = true
		err2 := resp.Body.Close()
		if s.Debug && err2 != nil {
			log.Println("error closing resp body")
		}
	}
	defer closeResponse()

	var limited *TooManyRequests
	if resp.StatusCode == http.StatusTooManyRequests {
		// Keep the bucket locked until the 429 body updates shared limits.
		response, err = readBody(resp)
		if err == nil {
			var decoded TooManyRequests
			if err = Unmarshal(response, &decoded); err == nil {
				limited = &decoded
			}
		}
		var rlLimited *ratelimit.TooManyRequests
		if limited != nil {
			rlLimited = &ratelimit.TooManyRequests{
				Message:    limited.Message,
				RetryAfter: limited.RetryAfter,
				Global:     limited.Global,
			}
		}
		releaseErr := bucket.ReleaseWithLimit(resp.Header, rlLimited)
		if err != nil {
			return nil, err
		}
		if releaseErr != nil {
			return nil, releaseErr
		}
	} else {
		// Successful responses do not need to serialize body downloads.
		if err = bucket.Release(resp.Header); err != nil {
			return nil, err
		}
		response, err = readBody(resp)
		if err != nil {
			return nil, err
		}
	}

	if s.Debug {

		log.Printf("API RESPONSE  STATUS :: %s\n", resp.Status)
		for k, v := range resp.Header {
			log.Printf("API RESPONSE  HEADER :: [%s] = %+v\n", k, v)
		}
		log.Printf("API RESPONSE    BODY :: [%s]\n\n\n", response)
	}

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusCreated:
	case http.StatusNoContent:
	case http.StatusInternalServerError:
		fallthrough
	case http.StatusServiceUnavailable:
		fallthrough
	case http.StatusGatewayTimeout:
		fallthrough
	case http.StatusBadGateway:
		// Retry sending request if possible
		if sequence < cfg.MaxRestRetries {
			if ctxErr := req.Context().Err(); ctxErr != nil {
				err = ctxErr
				return
			}

			closeResponse()
			s.log(LogInformational, "%s Failed (%s), Retrying...", req.URL.String(), resp.Status)
			if _, err = s.Ratelimiter.LockBucketObjectContext(req.Context(), bucket); err != nil {
				return nil, err
			}
			response, err = s.requestWithConfig(cfg, bucket, sequence+1, rateLimitRetries, true)
		} else {
			err = fmt.Errorf("Exceeded Max retries HTTP %s, %s", resp.Status, response)
		}
	case http.StatusTooManyRequests:
		rl := limited

		if cfg.ShouldRetryOnRateLimit && rateLimitRetries < cfg.MaxRateLimitRetries {
			closeResponse()
			s.log(LogInformational, "Rate Limiting %s, retry in %v", req.URL.String(), rl.RetryAfter)
			s.handleEvent(rateLimitEventType, &RateLimit{TooManyRequests: rl, URL: req.URL.String()})

			// The shared bucket/global state now supplies the retry delay.
			var started time.Time
			if cfg.metrics != nil {
				started = time.Now()
			}
			_, err = s.Ratelimiter.LockBucketObjectContext(req.Context(), bucket)
			if cfg.metrics != nil {
				cfg.metrics.RateLimitWait += time.Since(started)
			}
			if err != nil {
				return nil, err
			}
			response, err = s.requestWithConfig(cfg, bucket, sequence, rateLimitRetries+1, true)
		} else {
			err = &RateLimitError{&RateLimit{TooManyRequests: rl, URL: req.URL.String()}}
		}
	case http.StatusUnauthorized:
		if !strings.HasPrefix(s.Token, "Bot ") {
			s.log(LogInformational, "%s", ErrUnauthorized.Error())
			err = ErrUnauthorized
		}
		fallthrough
	default: // Error condition
		err = newRestError(req, resp, response)
	}

	return
}

// BucketIDFromURL returns the rate limit bucket key for a request URL:
// everything before the query string. It does not allocate.
func BucketIDFromURL(urlStr string) string {
	if i := strings.IndexByte(urlStr, '?'); i >= 0 {
		return urlStr[:i]
	}
	return urlStr
}

// maxBodyPrealloc bounds the output buffer preallocated from a response's
// Content-Length, so a broken or hostile server cannot make the client
// allocate unbounded memory for a single response.
const maxBodyPrealloc = 1 << 24 // 16 MiB

// readBody reads the whole response body. When the response declares a
// Content-Length within a sane bound, the output buffer is allocated once at
// exactly that size instead of io.ReadAll's grow-from-512-bytes doubling,
// which reallocates and copies a multi-kilobyte Discord payload several times.
//
// NOTE: a zero Content-Length is NOT special-cased here even though it means
// "empty body" on the wire: mocked transports in user code routinely return
// responses with ContentLength unset (zero) alongside a real body, and
// skipping the read would silently hand those callers an empty response.
func readBody(resp *http.Response) ([]byte, error) {
	if resp.ContentLength <= 0 || resp.ContentLength > maxBodyPrealloc {
		return io.ReadAll(resp.Body)
	}
	// One byte of headroom detects a lying Content-Length inside the loop.
	buf := make([]byte, 0, resp.ContentLength+1)
	for len(buf) < cap(buf) {
		n, err := resp.Body.Read(buf[len(buf):cap(buf)])
		buf = buf[:len(buf)+n]
		if err != nil {
			if err == io.EOF {
				err = nil
			}
			return buf, err
		}
	}
	// Declared length was filled exactly; drain any excess defensively.
	rest, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if len(rest) == 0 {
		return buf, nil
	}
	return append(buf, rest...), nil
}

func unmarshal(data []byte, v interface{}) error {
	err := Unmarshal(data, v)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrJSONUnmarshal, err)
	}

	return nil
}
