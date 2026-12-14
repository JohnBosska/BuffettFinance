package cache

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestConfig(t *testing.T) {
	t.Setenv("REDIS_ADDR", "")
	t.Setenv("REDIS_DB", "")
	t.Setenv("REDIS_PASSWORD", "")
	o, err := options()
	if err != nil || o.Addr != "localhost:6379" || o.DB != 0 || o.Password != "" {
		t.Fatal("bad defaults")
	}
	t.Setenv("REDIS_ADDR", "redis:6380")
	t.Setenv("REDIS_DB", "3")
	t.Setenv("REDIS_PASSWORD", "test")
	o, err = options()
	if err != nil || o.Addr != "redis:6380" || o.DB != 3 || o.Password != "test" {
		t.Fatal("bad overrides")
	}
	for _, s := range []string{"-1", "wrong"} {
		t.Setenv("REDIS_DB", s)
		if _, err := options(); err == nil {
			t.Error(s)
		}
	}
}
func TestRedisIntegration(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("set INTEGRATION=1")
	}
	ctx := context.Background()
	c, err := Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	key := fmt.Sprintf("test:ledger:%d", time.Now().UnixNano())
	defer c.Delete(ctx, key)
	if _, ok, err := c.Get(ctx, key); err != nil || ok {
		t.Fatal("expected miss", err)
	}
	if err := c.Set(ctx, key, []byte("123"), time.Second); err != nil {
		t.Fatal(err)
	}
	if b, ok, err := c.Get(ctx, key); err != nil || !ok || string(b) != "123" {
		t.Fatal("expected hit", err)
	}
	time.Sleep(1100 * time.Millisecond)
	if _, ok, err := c.Get(ctx, key); err != nil || ok {
		t.Fatal("expected expiry", err)
	}
}
