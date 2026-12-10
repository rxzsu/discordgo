package metrics

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync/atomic"

	"github.com/rxzsu/discordgo/v2"
)

// Collector aggregates Discordgo Gateway and REST metrics and exposes them
// as Prometheus text or JSON HTTP endpoints.
type Collector struct {
	session *discordgo.Session

	restRequests      atomic.Int64
	restErrors        atomic.Int64
	restRetries       atomic.Int64
	restRateLimitNs   atomic.Int64
	restDurationNsSum atomic.Int64
}

// NewCollector creates a Collector bound to s (s may be nil if only REST
// metrics are recorded).
func NewCollector(s *discordgo.Session) *Collector {
	return &Collector{session: s}
}

// ObserveREST is a discordgo.RequestObserver callback that records REST
// request counts, errors, retries, rate-limit waits, and total duration.
func (c *Collector) ObserveREST(m discordgo.RESTRequestMetrics) {
	c.restRequests.Add(1)
	if m.Error != nil {
		c.restErrors.Add(1)
	}
	if m.Retries > 0 {
		c.restRetries.Add(int64(m.Retries))
	}
	if m.RateLimitWait > 0 {
		c.restRateLimitNs.Add(m.RateLimitWait.Nanoseconds())
	}
	c.restDurationNsSum.Add(m.Duration.Nanoseconds())
}

// Snapshot holds a point-in-time view of Gateway and REST metrics.
type Snapshot struct {
	RESTRequests      int64   `json:"rest_requests_total"`
	RESTErrors        int64   `json:"rest_errors_total"`
	RESTRetries       int64   `json:"rest_retries_total"`
	RESTRateLimitMs   float64 `json:"rest_ratelimit_wait_ms_total"`
	RESTDurationMsSum float64 `json:"rest_duration_ms_total"`
}

// Snapshot returns a point-in-time copy of the collected REST metrics.
func (c *Collector) Snapshot() Snapshot {
	return Snapshot{
		RESTRequests:      c.restRequests.Load(),
		RESTErrors:        c.restErrors.Load(),
		RESTRetries:       c.restRetries.Load(),
		RESTRateLimitMs:   float64(c.restRateLimitNs.Load()) / 1e6,
		RESTDurationMsSum: float64(c.restDurationNsSum.Load()) / 1e6,
	}
}

// Handler returns an http.Handler serving metrics in Prometheus text format.
func (c *Collector) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		snap := c.Snapshot()
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = fmt.Fprintf(w,
			"# TYPE discordgo_rest_requests_total counter\n"+
				"discordgo_rest_requests_total %d\n"+
				"# TYPE discordgo_rest_errors_total counter\n"+
				"discordgo_rest_errors_total %d\n"+
				"# TYPE discordgo_rest_retries_total counter\n"+
				"discordgo_rest_retries_total %d\n"+
				"# TYPE discordgo_rest_ratelimit_wait_ms_total counter\n"+
				"discordgo_rest_ratelimit_wait_ms_total %.3f\n"+
				"# TYPE discordgo_rest_duration_ms_total counter\n"+
				"discordgo_rest_duration_ms_total %.3f\n",
			snap.RESTRequests,
			snap.RESTErrors,
			snap.RESTRetries,
			snap.RESTRateLimitMs,
			snap.RESTDurationMsSum,
		)
	})
}

// JSONHandler returns an http.Handler serving metrics as JSON.
func (c *Collector) JSONHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(c.Snapshot())
	})
}
