package metrics

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rxzsu/discordgo/v2"
)

func TestCollectorPrometheusAndJSON(t *testing.T) {
	c := NewCollector(nil)
	c.ObserveREST(discordgo.RESTRequestMetrics{
		Method:        "GET",
		Duration:      10 * time.Millisecond,
		RateLimitWait: 2 * time.Millisecond,
		Retries:       1,
	})
	c.ObserveREST(discordgo.RESTRequestMetrics{
		Method:   "POST",
		Duration: 5 * time.Millisecond,
		Error:    errors.New("boom"),
	})

	// Test Prometheus handler
	rec := httptest.NewRecorder()
	c.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "discordgo_rest_requests_total 2") ||
		!strings.Contains(body, "discordgo_rest_errors_total 1") ||
		!strings.Contains(body, "discordgo_rest_retries_total 1") {
		t.Fatalf("unexpected prometheus body:\n%s", body)
	}

	// Test JSON handler
	recJSON := httptest.NewRecorder()
	c.JSONHandler().ServeHTTP(recJSON, httptest.NewRequest(http.MethodGet, "/metrics.json", nil))
	if recJSON.Code != http.StatusOK {
		t.Fatalf("json status = %d, want 200", recJSON.Code)
	}
	var snap Snapshot
	if err := json.Unmarshal(recJSON.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.RESTRequests != 2 || snap.RESTErrors != 1 || snap.RESTRetries != 1 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
}
