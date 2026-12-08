package goredisstore_test

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/throttled/throttled/v2/store/goredisstore.v9"
)

// recordHook answers every command itself, so no Redis server is needed,
// and records the arguments of each command.
type recordHook struct{ args *[][]interface{} }

func (h recordHook) DialHook(next redis.DialHook) redis.DialHook { return next }

func (h recordHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

func (h recordHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		*h.args = append(*h.args, cmd.Args())
		switch c := cmd.(type) {
		case *redis.BoolCmd:
			c.SetVal(true)
		case *redis.Cmd:
			c.SetVal(int64(1))
		}
		return nil
	}
}

// A key must not expire before the arrival time it stores. If the TTL is
// rounded down, the key can expire early and the next request for it sees
// an empty bucket.
func TestRedisStoreRoundsPartialSecondTTLUp(t *testing.T) {
	var args [][]interface{}
	c := redis.NewClient(&redis.Options{Addr: "localhost:1"})
	defer c.Close()
	c.AddHook(recordHook{&args})
	st, err := goredisstore.NewCtx(c, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	if _, err := st.SetIfNotExistsWithTTL(ctx, "key", 1, 1500*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CompareAndSwapWithTTL(ctx, "key", 1, 2, 1500*time.Millisecond); err != nil {
		t.Fatal(err)
	}

	if len(args) != 2 {
		t.Fatalf("expected 2 commands, got %v", args)
	}
	// SET key 1 ex <seconds> nx
	if got := args[0][4]; got != int64(2) {
		t.Errorf("SET with a TTL of 1.5s: expected an expiry of 2 seconds, got %v (%v)", got, args[0])
	}
	// EVAL script 1 key old new <seconds>
	if got := args[1][len(args[1])-1]; got != int64(2) {
		t.Errorf("compare-and-swap with a TTL of 1.5s: expected an expiry of 2 seconds, got %v (%v)", got, args[1])
	}
}
