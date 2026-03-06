package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/felipecaue-lb/desafio-rate-limiter/internal/entity"
	"github.com/felipecaue-lb/desafio-rate-limiter/internal/infra/storage"
)

func newTestLimiter(ipMax, tokenMax int, tokenConfigs map[string]entity.LimiterConfig) *RateLimiter {
	s := storage.NewMemoryStorage()
	ipCfg := entity.LimiterConfig{MaxRequests: ipMax, BlockDuration: 5 * time.Second}
	tokenCfg := entity.LimiterConfig{MaxRequests: tokenMax, BlockDuration: 5 * time.Second}
	return NewRateLimiter(s, ipCfg, tokenCfg, tokenConfigs, 1*time.Second)
}

func TestIPRateLimit(t *testing.T) {
	limiter := newTestLimiter(5, 100, nil)
	ctx := context.Background()

	for i := 0; i < 5; i++ {
		allowed, err := limiter.Allow(ctx, "192.168.1.1", "")
		if err != nil {
			t.Fatalf("request %d: unexpected error: %v", i+1, err)
		}
		if !allowed {
			t.Fatalf("request %d: expected allowed", i+1)
		}
	}

	// 6th request should be blocked
	allowed, err := limiter.Allow(ctx, "192.168.1.1", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if allowed {
		t.Fatal("expected 6th request to be blocked")
	}
}

func TestTokenRateLimit(t *testing.T) {
	limiter := newTestLimiter(5, 10, nil)
	ctx := context.Background()

	for i := 0; i < 10; i++ {
		allowed, err := limiter.Allow(ctx, "192.168.1.1", "abc123")
		if err != nil {
			t.Fatalf("request %d: unexpected error: %v", i+1, err)
		}
		if !allowed {
			t.Fatalf("request %d: expected allowed", i+1)
		}
	}

	// 11th request should be blocked
	allowed, err := limiter.Allow(ctx, "192.168.1.1", "abc123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if allowed {
		t.Fatal("expected 11th request to be blocked")
	}
}

func TestTokenPrecedenceOverIP(t *testing.T) {
	// IP limit: 5, Token limit: 20
	limiter := newTestLimiter(5, 20, nil)
	ctx := context.Background()

	// Send 15 requests with token — all should succeed (uses token limit of 20, not IP limit of 5)
	for i := 0; i < 15; i++ {
		allowed, err := limiter.Allow(ctx, "192.168.1.1", "mytoken")
		if err != nil {
			t.Fatalf("request %d: unexpected error: %v", i+1, err)
		}
		if !allowed {
			t.Fatalf("request %d: expected allowed (token limit is 20, sent %d)", i+1, i+1)
		}
	}
}

func TestBlockingPeriod(t *testing.T) {
	s := storage.NewMemoryStorage()
	ipCfg := entity.LimiterConfig{MaxRequests: 2, BlockDuration: 100 * time.Millisecond}
	tokenCfg := entity.LimiterConfig{MaxRequests: 100, BlockDuration: 100 * time.Millisecond}
	limiter := NewRateLimiter(s, ipCfg, tokenCfg, nil, 1*time.Second)
	ctx := context.Background()

	// Exhaust limit
	limiter.Allow(ctx, "10.0.0.1", "")
	limiter.Allow(ctx, "10.0.0.1", "")
	limiter.Allow(ctx, "10.0.0.1", "") // triggers block

	// Should be blocked
	allowed, _ := limiter.Allow(ctx, "10.0.0.1", "")
	if allowed {
		t.Fatal("expected blocked during blocking period")
	}

	// Wait for block to expire
	time.Sleep(150 * time.Millisecond)

	allowed, err := limiter.Allow(ctx, "10.0.0.1", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !allowed {
		t.Fatal("expected allowed after block period expires")
	}
}

func TestSpecificTokenConfig(t *testing.T) {
	tokenConfigs := map[string]entity.LimiterConfig{
		"premium": {MaxRequests: 50, BlockDuration: 5 * time.Second},
	}
	limiter := newTestLimiter(5, 10, tokenConfigs)
	ctx := context.Background()

	// "premium" token should have limit of 50, not default 10
	for i := 0; i < 30; i++ {
		allowed, err := limiter.Allow(ctx, "192.168.1.1", "premium")
		if err != nil {
			t.Fatalf("request %d: unexpected error: %v", i+1, err)
		}
		if !allowed {
			t.Fatalf("request %d: expected allowed (premium limit is 50)", i+1)
		}
	}
}

func TestDifferentIPsIndependent(t *testing.T) {
	limiter := newTestLimiter(3, 100, nil)
	ctx := context.Background()

	// Exhaust IP1 limit
	for i := 0; i < 3; i++ {
		limiter.Allow(ctx, "10.0.0.1", "")
	}
	allowed, _ := limiter.Allow(ctx, "10.0.0.1", "")
	if allowed {
		t.Fatal("expected IP1 to be blocked")
	}

	// IP2 should still work
	allowed, err := limiter.Allow(ctx, "10.0.0.2", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !allowed {
		t.Fatal("expected IP2 to be allowed (independent counter)")
	}
}
