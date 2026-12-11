package redigostore_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/gomodule/redigo/redis"

	"github.com/throttled/throttled/v2/store/redigostore"
)

// nxConn answers SETNX and SET ... NX as Redis does when the key does or
// does not exist yet, and records the arguments of each command.
type nxConn struct {
	recordConn
	exists bool
}

func (c *nxConn) Get() redis.Conn {
	return c
}

func (c *nxConn) Do(cmd string, args ...interface{}) (interface{}, error) {
	c.cmds = append(c.cmds, append([]interface{}{cmd}, args...))
	switch {
	case cmd == "SELECT":
		return "OK", nil
	case cmd == "SETNX" && c.exists:
		return int64(0), nil
	case cmd == "SET" && c.exists:
		return nil, nil
	case cmd == "SET":
		return "OK", nil
	}
	return int64(1), nil
}

// A separate EXPIRE would overwrite the TTL of a key that already exists.
func TestRedisStoreSetIfNotExistsWithTTLIsAtomic(t *testing.T) {
	for _, exists := range []bool{false, true} {
		t.Run(fmt.Sprintf("exists=%v", exists), func(t *testing.T) {
			conn := &nxConn{exists: exists}
			st, err := redigostore.New(conn, "", 0)
			if err != nil {
				t.Fatal(err)
			}

			set, err := st.SetIfNotExistsWithTTL("key", 1, 1500*time.Millisecond)
			if err != nil {
				t.Fatal(err)
			}
			if set == exists {
				t.Errorf("expected set=%v, got %v", !exists, set)
			}
			if got, want := fmt.Sprint(conn.cmds), "[[SELECT 0] [SET key 1 EX 2 NX]]"; got != want {
				t.Errorf("expected %s, got %s", want, got)
			}
		})
	}
}
