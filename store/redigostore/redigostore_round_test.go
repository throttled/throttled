package redigostore_test

import (
	"testing"
	"time"

	"github.com/gomodule/redigo/redis"

	"github.com/throttled/throttled/v2/store/redigostore"
)

// recordConn answers every command itself, so no Redis server is needed,
// and records the arguments of each command.
type recordConn struct{ cmds [][]interface{} }

func (c *recordConn) Get() redis.Conn {
	return c
}

func (c *recordConn) Close() error {
	return nil
}

func (c *recordConn) Err() error {
	return nil
}

func (c *recordConn) Send(string, ...interface{}) error {
	return nil
}

func (c *recordConn) Flush() error {
	return nil
}

func (c *recordConn) Receive() (interface{}, error) {
	return nil, nil
}

func (c *recordConn) Do(cmd string, args ...interface{}) (interface{}, error) {
	c.cmds = append(c.cmds, append([]interface{}{cmd}, args...))
	if cmd == "SELECT" {
		return "OK", nil
	}
	return int64(1), nil
}

// A key must not expire before the arrival time it stores. If the TTL is
// rounded down, the key can expire early and the next request for it sees
// an empty bucket.
func TestRedisStoreRoundsPartialSecondTTLUp(t *testing.T) {
	conn := &recordConn{}
	st, err := redigostore.New(conn, "", 0)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := st.SetIfNotExistsWithTTL("key", 1, 1500*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CompareAndSwapWithTTL("key", 1, 2, 1500*time.Millisecond); err != nil {
		t.Fatal(err)
	}

	for _, cmd := range conn.cmds {
		switch cmd[0] {
		case "SET":
			// SET key value EX <seconds> NX
			if len(cmd) != 6 || cmd[4] != int64(2) {
				t.Errorf("SET with a TTL of 1.5s: expected an expiry of 2 seconds, got %v", cmd)
			}
		case "EXPIRE", "EVAL":
			if got := cmd[len(cmd)-1]; got != int64(2) {
				t.Errorf("%s with a TTL of 1.5s: expected an expiry of 2 seconds, got %v (%v)", cmd[0], got, cmd)
			}
		}
	}
}
