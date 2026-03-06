package test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/felipecaue-lb/desafio-rate-limiter/internal/entity"
	"github.com/felipecaue-lb/desafio-rate-limiter/internal/infra/storage"
	"github.com/felipecaue-lb/desafio-rate-limiter/internal/infra/web"
	"github.com/felipecaue-lb/desafio-rate-limiter/internal/usecase"
	"github.com/go-chi/chi/v5"
)

func setupServer(t *testing.T, ipMax, tokenMax int, tokenConfigs map[string]entity.LimiterConfig) *httptest.Server {
	t.Helper()

	memStorage := storage.NewMemoryStorage()

	ipCfg := entity.LimiterConfig{MaxRequests: ipMax, BlockDuration: 200 * time.Millisecond}
	tokenCfg := entity.LimiterConfig{MaxRequests: tokenMax, BlockDuration: 200 * time.Millisecond}
	limiter := usecase.NewRateLimiter(memStorage, ipCfg, tokenCfg, tokenConfigs, 1*time.Second)

	r := chi.NewRouter()
	r.Use(web.RateLimiterMiddleware(limiter))
	r.Get("/", web.Handler)

	return httptest.NewServer(r)
}

func TestIntegration_IPRateLimit(t *testing.T) {
	server := setupServer(t, 5, 100, nil)
	defer server.Close()


	client := server.Client()

	for i := 0; i < 5; i++ {
		resp, err := client.Get(server.URL + "/")
		if err != nil {
			t.Fatalf("request %d: %v", i+1, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i+1, resp.StatusCode)
		}
	}

	// 6th request should be blocked
	resp, err := client.Get(server.URL + "/")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", resp.StatusCode)
	}
}

func TestIntegration_TokenRateLimit(t *testing.T) {
	server := setupServer(t, 5, 10, nil)
	defer server.Close()


	client := server.Client()

	for i := 0; i < 10; i++ {
		req, _ := http.NewRequest(http.MethodGet, server.URL+"/", nil)
		req.Header.Set("API_KEY", "test-token")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("request %d: %v", i+1, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i+1, resp.StatusCode)
		}
	}

	// 11th request should be blocked
	req, _ := http.NewRequest(http.MethodGet, server.URL+"/", nil)
	req.Header.Set("API_KEY", "test-token")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", resp.StatusCode)
	}
}

func TestIntegration_TokenPrecedence(t *testing.T) {
	// IP limit: 5, Token limit: 50
	server := setupServer(t, 5, 50, nil)
	defer server.Close()


	client := server.Client()

	// Send 30 requests with token — all should succeed (token limit is 50, not IP limit of 5)
	for i := 0; i < 30; i++ {
		req, _ := http.NewRequest(http.MethodGet, server.URL+"/", nil)
		req.Header.Set("API_KEY", "premium-token")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("request %d: %v", i+1, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d (token limit is 50)", i+1, resp.StatusCode)
		}
	}
}

func TestIntegration_BlockingPeriod(t *testing.T) {
	server := setupServer(t, 2, 100, nil)
	defer server.Close()


	client := server.Client()

	// Exhaust limit
	for i := 0; i < 3; i++ {
		resp, _ := client.Get(server.URL + "/")
		resp.Body.Close()
	}

	// Should be blocked
	resp, _ := client.Get(server.URL + "/")
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 during block, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// Wait for block to expire (200ms configured in setupServer)
	time.Sleep(250 * time.Millisecond)

	resp, err := client.Get(server.URL + "/")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 after block expires, got %d", resp.StatusCode)
	}
}

func TestIntegration_429ResponseFormat(t *testing.T) {
	server := setupServer(t, 1, 100, nil)
	defer server.Close()


	client := server.Client()

	// First request OK
	resp, _ := client.Get(server.URL + "/")
	resp.Body.Close()

	// Second request: 429
	resp, err := client.Get(server.URL + "/")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", resp.StatusCode)
	}

	body, _ := io.ReadAll(resp.Body)
	bodyStr := strings.TrimSpace(string(body))
	expected := "you have reached the maximum number of requests or actions allowed within a certain time frame"
	if bodyStr != expected {
		t.Fatalf("expected body %q, got %q", expected, bodyStr)
	}
}

func TestIntegration_DifferentTokensDifferentLimits(t *testing.T) {
	tokenConfigs := map[string]entity.LimiterConfig{
		"basic":   {MaxRequests: 3, BlockDuration: 200 * time.Millisecond},
		"premium": {MaxRequests: 20, BlockDuration: 200 * time.Millisecond},
	}
	server := setupServer(t, 5, 10, tokenConfigs)
	defer server.Close()


	client := server.Client()

	// "basic" token: limit 3
	for i := 0; i < 3; i++ {
		req, _ := http.NewRequest(http.MethodGet, server.URL+"/", nil)
		req.Header.Set("API_KEY", "basic")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("basic request %d: %v", i+1, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("basic request %d: expected 200, got %d", i+1, resp.StatusCode)
		}
	}

	// 4th basic request: blocked
	req, _ := http.NewRequest(http.MethodGet, server.URL+"/", nil)
	req.Header.Set("API_KEY", "basic")
	resp, _ := client.Do(req)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("basic 4th request: expected 429, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// "premium" token: should still have capacity (limit 20)
	for i := 0; i < 15; i++ {
		req, _ := http.NewRequest(http.MethodGet, server.URL+"/", nil)
		req.Header.Set("API_KEY", "premium")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("premium request %d: %v", i+1, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("premium request %d: expected 200, got %d", i+1, resp.StatusCode)
		}
	}
}
