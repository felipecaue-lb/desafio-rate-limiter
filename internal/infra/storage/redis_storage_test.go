package storage

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestRedisStorage(t *testing.T) (*RedisStorage, *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("failed to start miniredis: %v", err)
	}

	client := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})

	return &RedisStorage{client: client}, mr
}

func TestRedisStorage_Increment(t *testing.T) {
	s, mr := newTestRedisStorage(t)
	defer mr.Close()
	ctx := context.Background()
	window := 1 * time.Second

	count, err := s.Increment(ctx, "ip:192.168.1.1", window)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected count 1, got %d", count)
	}

	count, err = s.Increment(ctx, "ip:192.168.1.1", window)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected count 2, got %d", count)
	}

	// Different key
	count, err = s.Increment(ctx, "ip:10.0.0.1", window)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected count 1 for different key, got %d", count)
	}
}

func TestRedisStorage_BlockAndIsBlocked(t *testing.T) {
	s, mr := newTestRedisStorage(t)
	defer mr.Close()
	ctx := context.Background()

	blocked, err := s.IsBlocked(ctx, "ip:192.168.1.1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if blocked {
		t.Fatal("expected not blocked initially")
	}

	err = s.Block(ctx, "ip:192.168.1.1", 5*time.Second)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	blocked, err = s.IsBlocked(ctx, "ip:192.168.1.1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !blocked {
		t.Fatal("expected blocked after Block()")
	}

	// Fast-forward time in miniredis
	mr.FastForward(6 * time.Second)

	blocked, err = s.IsBlocked(ctx, "ip:192.168.1.1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if blocked {
		t.Fatal("expected unblocked after TTL expires")
	}
}

func TestRedisStorage_Reset(t *testing.T) {
	s, mr := newTestRedisStorage(t)
	defer mr.Close()
	ctx := context.Background()
	window := 1 * time.Second

	s.Increment(ctx, "ip:192.168.1.1", window)
	s.Increment(ctx, "ip:192.168.1.1", window)
	s.Block(ctx, "ip:192.168.1.1", 5*time.Minute)

	err := s.Reset(ctx, "ip:192.168.1.1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	count, _ := s.Increment(ctx, "ip:192.168.1.1", window)
	if count != 1 {
		t.Fatalf("expected count 1 after reset, got %d", count)
	}

	blocked, _ := s.IsBlocked(ctx, "ip:192.168.1.1")
	if blocked {
		t.Fatal("expected not blocked after reset")
	}
}
