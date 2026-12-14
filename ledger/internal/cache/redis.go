package cache

import (
	"context"
	"fmt"
	"github.com/redis/go-redis/v9"
	"log/slog"
	"os"
	"strconv"
	"time"
)

type Redis struct {
	client *redis.Client
	prefix string
}

func options() (*redis.Options, error) {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}
	db := 0
	if s := os.Getenv("REDIS_DB"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("invalid REDIS_DB %q", s)
		}
		db = n
	}
	return &redis.Options{Addr: addr, DB: db, Password: os.Getenv("REDIS_PASSWORD"), MaxRetries: -1, DialTimeout: time.Second, ReadTimeout: time.Second, WriteTimeout: time.Second, ContextTimeoutEnabled: true}, nil
}
func Open(ctx context.Context) (*Redis, error) {
	opts, err := options()
	if err != nil {
		return nil, err
	}
	client := redis.NewClient(opts)
	if err = client.Ping(ctx).Err(); err != nil {
		client.Close()
		return nil, fmt.Errorf("redis ping: %w", err)
	}
	slog.Info("Redis connected", "addr", opts.Addr, "db", opts.DB)
	return &Redis{client: client}, nil
}
func (r *Redis) Close() error { return r.client.Close() }
func (r *Redis) Get(ctx context.Context, key string) ([]byte, bool, error) {
	b, err := r.client.Get(ctx, r.prefix+key).Bytes()
	if err == redis.Nil {
		return nil, false, nil
	}
	return b, err == nil, err
}
func (r *Redis) Set(ctx context.Context, key string, b []byte, ttl time.Duration) error {
	return r.client.Set(ctx, r.prefix+key, b, ttl).Err()
}
func (r *Redis) Delete(ctx context.Context, key string) error {
	return r.client.Del(ctx, r.prefix+key).Err()
}
func (r *Redis) Scope(prefix string) *Redis { return &Redis{client: r.client, prefix: prefix} }
