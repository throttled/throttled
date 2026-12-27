package throttled_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/throttled/throttled/v2"
	"github.com/throttled/throttled/v2/store"
)

// Ensure that the current implementation remains compatible with the
// supported but deprecated usage until the next major version.
func TestDeprecatedUsage(t *testing.T) {
	// Declare interfaces to statically check that names haven't changed
	var st throttled.Store
	var thr *throttled.Throttler
	var q throttled.Quota

	st = store.NewMemStore(100)
	vary := &throttled.VaryBy{Path: true}
	q = throttled.PerMin(2)
	thr = throttled.RateLimit(q, vary, st)
	handler := thr.Throttle(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))

	cases := []struct {
		path    string
		code    int
		headers map[string]string
	}{
		{"/foo", 200, map[string]string{"X-Ratelimit-Limit": "2", "X-Ratelimit-Remaining": "1", "X-Ratelimit-Reset": "30"}},
		{"/foo", 200, map[string]string{"X-Ratelimit-Limit": "2", "X-Ratelimit-Remaining": "0", "X-Ratelimit-Reset": "60"}},
		{"/foo", 429, map[string]string{"X-Ratelimit-Limit": "2", "X-Ratelimit-Remaining": "0", "X-Ratelimit-Reset": "60", "Retry-After": "30"}},
		{"/bar", 200, map[string]string{"X-Ratelimit-Limit": "2", "X-Ratelimit-Remaining": "1", "X-Ratelimit-Reset": "30"}},
	}

	for i, c := range cases {
		req, err := http.NewRequest("GET", c.path, nil)
		if err != nil {
			t.Fatal(err)
		}

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if have, want := rr.Code, c.code; have != want {
			t.Errorf("Expected request %d at %s to return %d but got %d",
				i, c.path, want, have)
		}

		for name, want := range c.headers {
			if have := rr.HeaderMap.Get(name); have != want {
				t.Errorf("Expected request %d at %s to have header '%s: %s' but got '%s'",
					i, c.path, name, want, have)
			}
		}
	}
}

// An unset RateLimiter must reach the Error handler, as it does for
// HTTPRateLimiterCtx, instead of panicking on the wrapped nil limiter.
func TestDeprecatedHTTPRateLimiterUnset(t *testing.T) {
	var gotErr error
	limiter := throttled.HTTPRateLimiter{
		Error: func(w http.ResponseWriter, r *http.Request, err error) {
			gotErr = err
			w.WriteHeader(http.StatusInternalServerError)
		},
	}
	handler := limiter.RateLimit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler called without a RateLimiter")
	}))

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, httptest.NewRequest("GET", "/", nil))

	if gotErr == nil {
		t.Fatal("Error handler was not called")
	}
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusInternalServerError)
	}
}

// RateLimit can't return an error, so invalid configuration must panic
// during setup instead of falling back to a default rate or panicking on
// the first request.
func TestDeprecatedRateLimitInvalidConfig(t *testing.T) {
	cases := []struct {
		name  string
		quota throttled.Quota
		store throttled.GCRAStore
	}{
		{"zero rate", throttled.PerHour(0), store.NewMemStore(0)},
		{"nil store", throttled.PerHour(1), nil},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("RateLimit did not panic")
				}
			}()
			throttled.RateLimit(c.quota, nil, c.store)
		})
	}
}

// A negative count has always been treated as a count of one over the
// same period. In particular, the period must not fall back to a second.
func TestDeprecatedRateLimitNegativeCount(t *testing.T) {
	limiter := throttled.RateLimit(throttled.PerHour(-1), nil, store.NewMemStore(0))
	handler := limiter.Throttle(http.NotFoundHandler())

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, httptest.NewRequest("GET", "/", nil))

	if have, want := rr.Header().Get("X-Ratelimit-Reset"), "3600"; have != want {
		t.Errorf("X-Ratelimit-Reset = %q, want %q", have, want)
	}
}
