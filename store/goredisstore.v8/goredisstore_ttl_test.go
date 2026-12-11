package goredisstore_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/throttled/throttled/v2/store/goredisstore.v8"
)

var errRecorded = errors.New("command recorded, not sent")

// stopHook records each command and stops it before it reaches a server.
type stopHook struct{ args *[][]interface{} }

func (h stopHook) BeforeProcess(ctx context.Context, cmd redis.Cmder) (context.Context, error) {
	*h.args = append(*h.args, cmd.Args())
	return ctx, errRecorded
}

func (h stopHook) AfterProcess(context.Context, redis.Cmder) error { return nil }

func (h stopHook) BeforeProcessPipeline(ctx context.Context, _ []redis.Cmder) (context.Context, error) {
	return ctx, nil
}

func (h stopHook) AfterProcessPipeline(context.Context, []redis.Cmder) error { return nil }

// A separate EXPIRE would overwrite the TTL of a key that already exists.
func TestRedisStoreSetIfNotExistsWithTTLIsAtomic(t *testing.T) {
	var args [][]interface{}
	c := redis.NewClient(&redis.Options{Addr: "localhost:1"})
	defer c.Close()
	c.AddHook(stopHook{&args})
	st, err := goredisstore.NewCtx(c, "")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := st.SetIfNotExistsWithTTL(context.Background(), "key", 1, 1500*time.Millisecond); err != errRecorded {
		t.Fatalf("expected the recorded command error, got %v", err)
	}
	if got, want := fmt.Sprint(args), "[[set key 1 ex 2 nx]]"; got != want {
		t.Errorf("expected %s, got %s", want, got)
	}
}
