package goredisstore_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/go-redis/redis"
	"github.com/throttled/throttled/v2/store/goredisstore"
)

// A separate EXPIRE would overwrite the TTL of a key that already exists.
func TestRedisStoreSetIfNotExistsWithTTLIsAtomic(t *testing.T) {
	var args [][]interface{}
	c := redis.NewClient(&redis.Options{Addr: "localhost:1"})
	defer c.Close()
	// Record each command instead of sending it to a server.
	c.WrapProcess(func(func(redis.Cmder) error) func(redis.Cmder) error {
		return func(cmd redis.Cmder) error {
			args = append(args, cmd.Args())
			return nil
		}
	})
	st, err := goredisstore.New(c, "")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := st.SetIfNotExistsWithTTL("key", 1, 1500*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if got, want := fmt.Sprint(args), "[[set key 1 ex 2 nx]]"; got != want {
		t.Errorf("expected %s, got %s", want, got)
	}
}
