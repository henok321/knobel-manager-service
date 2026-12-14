package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

func TestMetricsLabelsUseRoutePatternNotRawPath(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle("GET /games/{gameId}", Metrics()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	// promhttp lowercases the method label. The counter sits in the global registry, so a repeated run in the
	// same process starts from whatever the previous one left behind: compare the delta, not the total.
	pattern := HTTPRequestsTotal.WithLabelValues("GET /games/{gameId}", "get", "200")
	before := testutil.ToFloat64(pattern)

	for _, id := range []string{"1", "2", "3"} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/games/"+id, nil)
		mux.ServeHTTP(httptest.NewRecorder(), req)
	}

	assert.Equal(t, 3, int(testutil.ToFloat64(pattern)-before), "distinct IDs must collapse into one series keyed by the route template")

	rawPathSeries := testutil.ToFloat64(HTTPRequestsTotal.WithLabelValues("games/1", "get", "200"))
	assert.Equal(t, 0, int(rawPathSeries), "raw request paths must never become metric label values")
}
