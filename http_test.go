package throttled_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/throttled/throttled/v2"
)

type stubLimiter struct {
}

func (sl *stubLimiter) RateLimitCtx(_ context.Context, key string, quantity int) (bool, throttled.RateLimitResult, error) {
	switch key {
	case "limit":
		result := throttled.RateLimitResult{
			Limit:      -1,
			Remaining:  -1,
			ResetAfter: -1,
			RetryAfter: time.Minute,
		}
		return true, result, nil
	case "limit-with-reset":
		return true, throttled.RateLimitResult{
			Limit:      1,
			Remaining:  0,
			ResetAfter: time.Minute + 500*time.Millisecond,
			RetryAfter: time.Minute,
		}, nil
	case "reset-now":
		return false, throttled.RateLimitResult{ResetAfter: 0, RetryAfter: -1}, nil
	case "error":
		result := throttled.RateLimitResult{}
		return false, result, errors.New("stubLimiter error")
	default:
		result := throttled.RateLimitResult{
			Limit:      1,
			Remaining:  2,
			ResetAfter: time.Minute,
			RetryAfter: -1,
		}
		return false, result, nil
	}
}

type pathGetter struct{}

func (*pathGetter) Key(r *http.Request) string {
	return r.URL.Path
}

type httpTestCase struct {
	path    string
	code    int
	headers map[string]string
}

func TestHTTPRateLimiter(t *testing.T) {
	limiter := throttled.HTTPRateLimiterCtx{
		RateLimiter: &stubLimiter{},
		VaryBy:      &pathGetter{},
	}

	handler := limiter.RateLimit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))

	runHTTPTestCases(t, handler, []httpTestCase{
		{"ok", 200, map[string]string{"X-Ratelimit-Limit": "1", "X-Ratelimit-Remaining": "2", "X-Ratelimit-Reset": "60"}},
		{"error", 500, map[string]string{}},
		{"limit", 429, map[string]string{"Retry-After": "60"}},
	})
}

func TestHTTPRateLimiterWithUnixReset(t *testing.T) {
	limiter := throttled.HTTPRateLimiterCtx{
		RateLimiter: &stubLimiter{},
		VaryBy:      &pathGetter{},
	}
	handler := limiter.RateLimitWithUnixReset(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for _, tc := range []struct {
		path       string
		status     int
		resetAfter time.Duration
		retryAfter string
	}{
		{"ok", http.StatusOK, time.Minute, ""},
		{"limit-with-reset", http.StatusTooManyRequests, time.Minute + 500*time.Millisecond, "60"},
		{"reset-now", http.StatusOK, 0, ""},
		{"limit", http.StatusTooManyRequests, -1, "60"},
		{"error", http.StatusInternalServerError, -1, ""},
	} {
		t.Run(tc.path, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, tc.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			rr := httptest.NewRecorder()
			before := time.Now()
			handler.ServeHTTP(rr, req)
			after := time.Now()
			if rr.Code != tc.status {
				t.Errorf("status = %d, want %d", rr.Code, tc.status)
			}
			if retry := rr.Header().Get("Retry-After"); retry != tc.retryAfter {
				t.Errorf("Retry-After = %q, want %q", retry, tc.retryAfter)
			}
			reset := rr.Header().Get("X-RateLimit-Reset")
			if tc.resetAfter < 0 {
				if reset != "" {
					t.Errorf("X-RateLimit-Reset = %q, want no header", reset)
				}
				return
			}
			seconds, err := strconv.ParseInt(reset, 10, 64)
			if err != nil {
				t.Fatalf("X-RateLimit-Reset = %q, want Unix seconds", reset)
			}
			if tc.resetAfter == 0 {
				if seconds < before.Unix() || seconds > after.Unix() {
					t.Errorf("X-RateLimit-Reset = %d, want current Unix second", seconds)
				}
				return
			}
			resetTime := time.Unix(seconds, 0)
			if resetTime.Before(before.Add(tc.resetAfter)) || !resetTime.Before(after.Add(tc.resetAfter+time.Second)) {
				t.Errorf("X-RateLimit-Reset = %v, want %v from the request rounded up", resetTime, tc.resetAfter)
			}
		})
	}
}

type fixedClockStore struct {
	throttled.GCRAStoreCtx
	now   time.Time
	value int64
}

func (s *fixedClockStore) GetWithTime(context.Context, string) (int64, time.Time, error) {
	return s.value, s.now, nil
}

func (s *fixedClockStore) SetIfNotExistsWithTTL(_ context.Context, _ string, value int64, _ time.Duration) (bool, error) {
	s.value = value
	return true, nil
}

func TestHTTPRateLimiterUnixResetUsesGCRAStoreTime(t *testing.T) {
	store := &fixedClockStore{now: time.Unix(1700000000, 500_000_000), value: -1}
	gcra, err := throttled.NewGCRARateLimiterCtx(store, throttled.RateQuota{MaxRate: throttled.PerSec(1)})
	if err != nil {
		t.Fatal(err)
	}
	limiter := throttled.HTTPRateLimiterCtx{RateLimiter: gcra}
	handler := limiter.RateLimitWithUnixReset(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for _, status := range []int{http.StatusOK, http.StatusTooManyRequests} {
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))
		if rr.Code != status {
			t.Fatalf("status = %d, want %d", rr.Code, status)
		}
		if reset := rr.Header().Get("X-RateLimit-Reset"); reset != "1700000002" {
			t.Errorf("status %d: X-RateLimit-Reset = %q, want 1700000002", status, reset)
		}
	}
}

func TestCustomHTTPRateLimiterHandlers(t *testing.T) {
	limiter := throttled.HTTPRateLimiterCtx{
		RateLimiter: &stubLimiter{},
		VaryBy:      &pathGetter{},
		DeniedHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "custom limit exceeded", 400)
		}),
		Error: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "custom internal error", 501)
		},
	}

	handler := limiter.RateLimit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))

	runHTTPTestCases(t, handler, []httpTestCase{
		{"limit", 400, map[string]string{}},
		{"error", 501, map[string]string{}},
	})
}

func runHTTPTestCases(t *testing.T, h http.Handler, cs []httpTestCase) {
	for i, c := range cs {
		req, err := http.NewRequest("GET", c.path, nil)
		if err != nil {
			t.Fatal(err)
		}

		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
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

func BenchmarkHTTPRateLimiter(b *testing.B) {
	limiter := throttled.HTTPRateLimiterCtx{
		RateLimiter: &stubLimiter{},
		VaryBy:      &pathGetter{},
	}
	h := limiter.RateLimit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	r, err := http.NewRequest("GET", "/", nil)
	if err != nil {
		b.Fatal(err)
	}
	w := httptest.NewRecorder()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.ServeHTTP(w, r)
	}
	_ = w.Body
}
