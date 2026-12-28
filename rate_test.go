package throttled_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/throttled/throttled/v2"
	"github.com/throttled/throttled/v2/store/memstore"
)

const deniedStatus = 429

type testStore struct {
	store throttled.GCRAStoreCtx

	clock       time.Time
	failUpdates bool
}

func (ts *testStore) GetWithTime(ctx context.Context, key string) (int64, time.Time, error) {
	v, _, e := ts.store.GetWithTime(ctx, key)
	return v, ts.clock, e
}

func (ts *testStore) SetIfNotExistsWithTTL(ctx context.Context, key string, value int64, ttl time.Duration) (bool, error) {
	if ts.failUpdates {
		return false, nil
	}
	return ts.store.SetIfNotExistsWithTTL(ctx, key, value, ttl)
}

func (ts *testStore) CompareAndSwapWithTTL(ctx context.Context, key string, old, new int64, ttl time.Duration) (bool, error) {
	if ts.failUpdates {
		return false, nil
	}
	return ts.store.CompareAndSwapWithTTL(ctx, key, old, new, ttl)
}

// raceStore runs onGet once, after the next GetWithTime has taken its snapshot
// and before that caller can swap. That is the window a concurrent request
// uses to win the compare-and-swap.
type raceStore struct {
	store throttled.GCRAStoreCtx
	clock time.Time
	onGet func()
}

func (s *raceStore) GetWithTime(ctx context.Context, key string) (int64, time.Time, error) {
	v, _, err := s.store.GetWithTime(ctx, key)
	if s.onGet != nil {
		fn := s.onGet
		s.onGet = nil
		fn()
	}
	return v, s.clock, err
}

func (s *raceStore) SetIfNotExistsWithTTL(ctx context.Context, key string, value int64, ttl time.Duration) (bool, error) {
	return s.store.SetIfNotExistsWithTTL(ctx, key, value, ttl)
}

func (s *raceStore) CompareAndSwapWithTTL(ctx context.Context, key string, old, new int64, ttl time.Duration) (bool, error) {
	return s.store.CompareAndSwapWithTTL(ctx, key, old, new, ttl)
}

func TestRateLimit(t *testing.T) {
	limit := 5
	rq := throttled.RateQuota{MaxRate: throttled.PerSec(1), MaxBurst: limit - 1}
	start := time.Unix(0, 0)
	cases := []struct {
		now               time.Time
		volume, remaining int
		reset, retry      time.Duration
		limited           bool
	}{
		// You can never make a request larger than the maximum
		0: {start, 6, 5, 0, -1, true},
		// Rate limit normal requests appropriately
		1:  {start, 1, 4, time.Second, -1, false},
		2:  {start, 1, 3, 2 * time.Second, -1, false},
		3:  {start, 1, 2, 3 * time.Second, -1, false},
		4:  {start, 1, 1, 4 * time.Second, -1, false},
		5:  {start, 1, 0, 5 * time.Second, -1, false},
		6:  {start, 1, 0, 5 * time.Second, time.Second, true},
		7:  {start.Add(3000 * time.Millisecond), 1, 2, 3000 * time.Millisecond, -1, false},
		8:  {start.Add(3100 * time.Millisecond), 1, 1, 3900 * time.Millisecond, -1, false},
		9:  {start.Add(4000 * time.Millisecond), 1, 1, 4000 * time.Millisecond, -1, false},
		10: {start.Add(8000 * time.Millisecond), 1, 4, 1000 * time.Millisecond, -1, false},
		11: {start.Add(9500 * time.Millisecond), 1, 4, 1000 * time.Millisecond, -1, false},
		// Zero-volume request just peeks at the state
		12: {start.Add(9500 * time.Millisecond), 0, 4, time.Second, -1, false},
		// High-volume request uses up more of the limit
		13: {start.Add(9500 * time.Millisecond), 2, 2, 3 * time.Second, -1, false},
		// Large requests cannot exceed limits
		14: {start.Add(9500 * time.Millisecond), 5, 2, 3 * time.Second, 3 * time.Second, true},
		// A request larger than the maximum reports the current state
		15: {start.Add(9500 * time.Millisecond), 6, 2, 3 * time.Second, -1, true},
		// Requesting value larger than the maximum after some values have been added to store and state was reset by timeout
		16: {start.Add(15000 * time.Millisecond), 6, 5, 0, -1, true},
	}

	mst, err := memstore.NewCtx(0)
	if err != nil {
		t.Fatal(err)
	}
	st := testStore{store: mst}

	rl, err := throttled.NewGCRARateLimiterCtx(&st, rq)
	if err != nil {
		t.Fatal(err)
	}

	// Start the server
	for i, c := range cases {
		st.clock = c.now

		limited, context, err := rl.RateLimitCtx(context.Background(), "foo", c.volume)
		if err != nil {
			t.Fatalf("%d: %#v", i, err)
		}

		if limited != c.limited {
			t.Errorf("%d: expected Limited to be %t but got %t", i, c.limited, limited)
		}

		if have, want := context.Limit, limit; have != want {
			t.Errorf("%d: expected Limit to be %d but got %d", i, want, have)
		}

		if have, want := context.Remaining, c.remaining; have != want {
			t.Errorf("%d: expected Remaining to be %d but got %d", i, want, have)
		}

		if have, want := context.ResetAfter, c.reset; have != want {
			t.Errorf("%d: expected ResetAfter to be %s but got %s", i, want, have)
		}

		if have, want := context.RetryAfter, c.retry; have != want {
			t.Errorf("%d: expected RetryAfter to be %d but got %d", i, want, have)
		}
	}
}

func TestRateLimitCustomPeriod(t *testing.T) {
	period := 10 * time.Millisecond
	rq := throttled.RateQuota{throttled.PerDuration(3, period), 0}
	mst, err := memstore.NewCtx(27)
	if err != nil {
		t.Fatal(err)
	}

	st := testStore{store: mst}
	rl, err := throttled.NewGCRARateLimiterCtx(&st, rq)
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 27; i++ {
		limited, _, err := rl.RateLimitCtx(context.Background(), "bar", 1)
		if err != nil {
			t.Fatal(err)
		}

		if i != 0 && i%3 == 0 && !limited {
			t.Errorf("%d is expected to be limited", i)
		}

		if limited {
			time.Sleep(period)
		}
	}
}

func TestRateLimitUpdateFailures(t *testing.T) {
	rq := throttled.RateQuota{MaxRate: throttled.PerSec(1), MaxBurst: 1}
	mst, err := memstore.NewCtx(0)
	if err != nil {
		t.Fatal(err)
	}
	st := testStore{store: mst, failUpdates: true}
	rl, err := throttled.NewGCRARateLimiterCtx(&st, rq)
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := rl.RateLimitCtx(context.Background(), "foo", 1); err == nil {
		t.Error("Expected limiting to fail when store updates fail")
	}
}

func TestRateLimitUpdateFailuresWithRetryLimitSetToTwo(t *testing.T) {
	rq := throttled.RateQuota{MaxRate: throttled.PerSec(1), MaxBurst: 1}
	mst, err := memstore.NewCtx(0)
	if err != nil {
		t.Fatal(err)
	}
	st := testStore{store: mst, failUpdates: true}
	rl, err := throttled.NewGCRARateLimiterCtx(&st, rq)
	if err != nil {
		t.Fatal(err)
	}

	rl.SetMaxCASAttemptsLimit(2)

	_, _, err = rl.RateLimit("foo", 1)
	if err == nil {
		t.Error("Expected limiting to fail when store updates fail")
	}
	assert.EqualError(t, err, "Failed to store updated rate limit data for key foo after 2 attempts")
}

func TestRateLimitPeekReturnsRetryAfter(t *testing.T) {
	period := 1 * time.Second
	rq := throttled.RateQuota{
		MaxRate:  throttled.PerDuration(3, period),
		MaxBurst: 0,
	}
	mst, err := memstore.NewCtx(1)
	if err != nil {
		t.Fatal(err)
	}

	st := testStore{store: mst}
	rl, err := throttled.NewGCRARateLimiterCtx(&st, rq)
	if err != nil {
		t.Fatal(err)
	}

	st.clock = time.Now()
	ctx := context.Background()
	limited, result, err := rl.RateLimitCtx(ctx, "foo", 1)
	if err != nil {
		t.Fatal(err)
	}
	if limited {
		t.Errorf("expected Limited to be %t but got %t", false, limited)
	}
	if result.RetryAfter != -1 {
		t.Errorf("expected RetryAfter to be -1 but got %s", result.RetryAfter)
	}
	limited, result, err = rl.RateLimitCtx(ctx, "foo", 1)
	if err != nil {
		t.Fatal(err)
	}
	if !limited {
		t.Errorf("expected Limited to be %t but got %t", true, limited)
	}
	if result.RetryAfter <= 0 {
		t.Errorf("expected RetryAfter to be bigger than 0 but got %s", result.RetryAfter)
	}
	limitedRetryAfter := result.RetryAfter

	// Now just "peek" and get the RetryAfter.
	limited, result, err = rl.RateLimitCtx(ctx, "foo", 0)
	if err != nil {
		t.Fatal(err)
	}
	// Peeking returns limited==false.
	if limited {
		t.Errorf("expected Limited to be %t but got %t", false, limited)
	}
	// Peeking returns the remaining amount (which should be 0 because it's limited).
	if result.Remaining != 0 {
		t.Errorf("expected Remaining to be %d but got %d", 0, result.Remaining)
	}
	if result.RetryAfter != limitedRetryAfter {
		t.Errorf("expected RetryAfter for peeking to be the same as before but got %s", result.RetryAfter)
	}
}

func TestRateLimitPeekLostCASDoesNotConsume(t *testing.T) {
	rq := throttled.RateQuota{MaxRate: throttled.PerSec(1), MaxBurst: 2}
	mst, err := memstore.NewCtx(0)
	if err != nil {
		t.Fatal(err)
	}
	st := &raceStore{store: mst, clock: time.Unix(0, 0)}
	rl, err := throttled.NewGCRARateLimiterCtx(st, rq)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	limited, _, err := rl.RateLimitCtx(ctx, "foo", 1)
	if err != nil {
		t.Fatal(err)
	}
	if limited {
		t.Fatal("first request should be allowed")
	}

	raced := false
	st.onGet = func() {
		raced = true
		limited, _, err := rl.RateLimitCtx(ctx, "foo", 1)
		if err != nil {
			t.Errorf("racing request: %v", err)
		}
		if limited {
			t.Error("racing request should be allowed")
		}
	}

	limited, _, err = rl.RateLimitCtx(ctx, "foo", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !raced {
		t.Fatal("peek did not observe a concurrent update")
	}
	if limited {
		t.Error("peek should not be limited")
	}

	limited, _, err = rl.RateLimitCtx(ctx, "foo", 1)
	if err != nil {
		t.Fatal(err)
	}
	if limited {
		t.Error("peek that lost a compare-and-swap consumed a request")
	}
}

func TestRateLimitPeekLostCreateDoesNotConsume(t *testing.T) {
	rq := throttled.RateQuota{MaxRate: throttled.PerSec(1), MaxBurst: 2}
	mst, err := memstore.NewCtx(0)
	if err != nil {
		t.Fatal(err)
	}
	st := &raceStore{store: mst, clock: time.Unix(0, 0)}
	rl, err := throttled.NewGCRARateLimiterCtx(st, rq)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	raced := false
	st.onGet = func() {
		raced = true
		limited, _, err := rl.RateLimitCtx(ctx, "foo", 1)
		if err != nil {
			t.Errorf("racing request: %v", err)
		}
		if limited {
			t.Error("racing request should be allowed")
		}
	}

	limited, _, err := rl.RateLimitCtx(ctx, "foo", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !raced {
		t.Fatal("peek did not observe a concurrent create")
	}
	if limited {
		t.Error("peek should not be limited")
	}

	for i := 0; i < 2; i++ {
		limited, _, err = rl.RateLimitCtx(ctx, "foo", 1)
		if err != nil {
			t.Fatal(err)
		}
		if limited {
			t.Fatalf("request %d after a raced peek was limited", i+1)
		}
	}
}

func TestRateLimitPeekRetryResetsRetryAfter(t *testing.T) {
	rq := throttled.RateQuota{MaxRate: throttled.PerSec(1), MaxBurst: 2}
	mst, err := memstore.NewCtx(0)
	if err != nil {
		t.Fatal(err)
	}
	st := &raceStore{store: mst, clock: time.Unix(0, 0)}
	rl, err := throttled.NewGCRARateLimiterCtx(st, rq)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	for i := 0; i < 3; i++ {
		limited, _, err := rl.RateLimitCtx(ctx, "foo", 1)
		if err != nil {
			t.Fatal(err)
		}
		if limited {
			t.Fatalf("request %d should be allowed", i+1)
		}
	}

	// The peek first sees the key over its limit, then the key expires
	// before the peek can swap, so the retry sees no key at all.
	expired := false
	st.onGet = func() {
		expired = true
		fresh, err := memstore.NewCtx(0)
		if err != nil {
			t.Fatal(err)
		}
		st.store = fresh
	}

	limited, res, err := rl.RateLimitCtx(ctx, "foo", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !expired {
		t.Fatal("peek did not observe the key expiring")
	}
	if limited {
		t.Error("peek should not be limited")
	}
	if res.RetryAfter != -1 {
		t.Errorf("peek after expiry returned stale RetryAfter %v; want -1", res.RetryAfter)
	}
}

func TestRateLimitOversizedQuantity(t *testing.T) {
	rq := throttled.RateQuota{MaxRate: throttled.PerSec(1), MaxBurst: 1}
	mst, err := memstore.NewCtx(0)
	if err != nil {
		t.Fatal(err)
	}
	st := testStore{store: mst, clock: time.Unix(0, 0)}
	rl, err := throttled.NewGCRARateLimiterCtx(&st, rq)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	// A quantity larger than the maximum is never permitted, however
	// large: the increment calculation must not overflow and wrap
	// around to a value that slips under the limit.
	checkOversized := func(wantRemaining int, wantResetAfter time.Duration) {
		t.Helper()
		limited, res, err := rl.RateLimitCtx(ctx, "foo", math.MaxInt)
		if err != nil {
			t.Fatal(err)
		}
		if !limited {
			t.Error("quantity larger than the maximum should be limited")
		}
		want := throttled.RateLimitResult{
			Limit: 2, Remaining: wantRemaining, ResetAfter: wantResetAfter, RetryAfter: -1,
		}
		if res != want {
			t.Errorf("oversized quantity reported %+v; want %+v", res, want)
		}
	}
	checkOrdinary := func(wantLimited bool) {
		t.Helper()
		limited, _, err := rl.RateLimitCtx(ctx, "foo", 1)
		if err != nil {
			t.Fatal(err)
		}
		if limited != wantLimited {
			t.Errorf("ordinary request limited = %v; want %v", limited, wantLimited)
		}
	}

	// Oversized requests report the state of an unused and a partly used
	// key without consuming or refunding allowance, so exactly two
	// ordinary requests are allowed.
	checkOversized(2, 0)
	checkOrdinary(false)
	checkOversized(1, time.Second)
	checkOrdinary(false)
	checkOrdinary(true)
}

func BenchmarkRateLimit(b *testing.B) {
	limit := 5
	rq := throttled.RateQuota{MaxRate: throttled.PerSec(1000), MaxBurst: limit - 1}
	mst, err := memstore.NewCtx(0)
	if err != nil {
		b.Fatal(err)
	}
	st := testStore{store: mst}

	rl, err := throttled.NewGCRARateLimiterCtx(&st, rq)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, err = rl.RateLimitCtx(context.Background(), "foo", 1)
	}
	_ = err
}

func TestNewGCRARateLimiterCtxInvalidConfig(t *testing.T) {
	st, err := memstore.NewCtx(0)
	assert.NoError(t, err)

	// A zero or negative rate must be reported by the constructor, which
	// already validates the quota, instead of panicking with an integer
	// divide by zero while building the Rate.
	for _, rate := range []throttled.Rate{
		throttled.PerSec(0),
		throttled.PerMin(0),
		throttled.PerHour(0),
		throttled.PerDay(0),
		throttled.PerDuration(0, time.Second),
		throttled.PerSec(-1),
	} {
		_, err := throttled.NewGCRARateLimiterCtx(st, throttled.RateQuota{MaxRate: rate})
		assert.Error(t, err)
	}

	// A negative burst must be reported, and the message must not rule out
	// zero, which is valid.
	_, err = throttled.NewGCRARateLimiterCtx(st, throttled.RateQuota{MaxRate: throttled.PerSec(1), MaxBurst: -1})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "MaxBurst must be greater than or equal to zero")
	_, err = throttled.NewGCRARateLimiterCtx(st, throttled.RateQuota{MaxRate: throttled.PerSec(1), MaxBurst: 0})
	assert.NoError(t, err)

	// A nil store must be reported by the constructor instead of
	// panicking on the first RateLimitCtx call.
	_, err = throttled.NewGCRARateLimiterCtx(nil, throttled.RateQuota{MaxRate: throttled.PerSec(1)})
	assert.Error(t, err)

	// The deprecated constructor must report a nil store too, rather
	// than wrapping it in a non-nil adapter that panics on first use.
	_, err = throttled.NewGCRARateLimiter(nil, throttled.RateQuota{MaxRate: throttled.PerSec(1)})
	assert.Error(t, err)
}
