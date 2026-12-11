package throttled

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"
)

var (
	// DefaultDeniedHandler is the default DeniedHandler for an
	// HTTPRateLimiter. It returns a 429 status code with a generic
	// message.
	DefaultDeniedHandler = http.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "limit exceeded", 429)
	}))

	// DefaultError is the default Error function for an HTTPRateLimiter.
	// It returns a 500 status code with a generic message.
	DefaultError = func(w http.ResponseWriter, r *http.Request, err error) {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
)

// HTTPRateLimiterCtx facilitates using a Limiter to limit HTTP requests.
type HTTPRateLimiterCtx struct {
	// DeniedHandler is called if the request is disallowed. If it is
	// nil, the DefaultDeniedHandler variable is used.
	DeniedHandler http.Handler

	// Error is called if the RateLimiter returns an error. If it is
	// nil, the DefaultErrorFunc is used.
	Error func(w http.ResponseWriter, r *http.Request, err error)

	// Limiter is call for each request to determine whether the
	// request is permitted and update internal state. It must be set.
	RateLimiter RateLimiterCtx

	// VaryBy is called for each request to generate a key for the
	// limiter. If it is nil, all requests use an empty string key.
	VaryBy interface {
		Key(*http.Request) string
	}
}

// RateLimit wraps an http.Handler to limit incoming requests.
// Requests that are not limited will be passed to the handler
// unchanged.  Limited requests will be passed to the DeniedHandler.
// X-RateLimit-Limit, X-RateLimit-Remaining, X-RateLimit-Reset and
// Retry-After headers will be written to the response based on the
// values in the RateLimitResult. X-RateLimit-Reset is expressed as
// the number of seconds until reset.
func (t *HTTPRateLimiterCtx) RateLimit(h http.Handler) http.Handler {
	return t.rateLimit(h, false)
}

// RateLimitWithUnixReset wraps h like RateLimit and writes X-RateLimit-Reset
// as Unix epoch seconds. Future reset times are rounded up to a whole second.
// For a GCRARateLimiterCtx, the timestamp uses the store's clock. For other
// limiters, it is calculated from ResetAfter when the limiter returns.
func (t *HTTPRateLimiterCtx) RateLimitWithUnixReset(h http.Handler) http.Handler {
	return t.rateLimit(h, true)
}

func (t *HTTPRateLimiterCtx) rateLimit(h http.Handler, unixReset bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if t.RateLimiter == nil {
			t.error(w, r, errors.New("You must set a RateLimiter on HTTPRateLimiter"))
			return
		}

		var k string
		if t.VaryBy != nil {
			k = t.VaryBy.Key(r)
		}

		var limited bool
		var result RateLimitResult
		var resetAt time.Time
		var err error
		if limiter, ok := t.RateLimiter.(*GCRARateLimiterCtx); unixReset && ok {
			limited, result, resetAt, err = limiter.rateLimitWithReset(r.Context(), k, 1)
		} else {
			limited, result, err = t.RateLimiter.RateLimitCtx(r.Context(), k, 1)
		}

		if err != nil {
			t.error(w, r, err)
			return
		}

		setRateLimitHeaders(w, result, unixReset, resetAt)

		if !limited {
			h.ServeHTTP(w, r)
		} else {
			dh := t.DeniedHandler
			if dh == nil {
				dh = DefaultDeniedHandler
			}
			dh.ServeHTTP(w, r)
		}
	})
}

func (t *HTTPRateLimiterCtx) error(w http.ResponseWriter, r *http.Request, err error) {
	e := t.Error
	if e == nil {
		e = DefaultError
	}
	e(w, r, err)
}

func setRateLimitHeaders(w http.ResponseWriter, context RateLimitResult, unixReset bool, resetAt time.Time) {
	if v := context.Limit; v >= 0 {
		w.Header().Add("X-RateLimit-Limit", strconv.Itoa(v))
	}

	if v := context.Remaining; v >= 0 {
		w.Header().Add("X-RateLimit-Remaining", strconv.Itoa(v))
	}

	if v := context.ResetAfter; v >= 0 {
		if unixReset {
			if resetAt.IsZero() {
				resetAt = time.Now().Add(v)
			}
			seconds := resetAt.Unix()
			if v > 0 && resetAt.Nanosecond() != 0 {
				seconds++
			}
			w.Header().Add("X-RateLimit-Reset", strconv.FormatInt(seconds, 10))
		} else {
			w.Header().Add("X-RateLimit-Reset", strconv.Itoa(int(math.Ceil(v.Seconds()))))
		}
	}

	if v := context.RetryAfter; v >= 0 {
		vi := int(math.Ceil(v.Seconds()))
		w.Header().Add("Retry-After", strconv.Itoa(vi))
	}
}
