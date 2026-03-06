package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/felipecaue-lb/desafio-rate-limiter/internal/entity"
	"github.com/felipecaue-lb/desafio-rate-limiter/internal/infra/storage"
	"github.com/felipecaue-lb/desafio-rate-limiter/internal/usecase"
)

func newTestHandler(ipMax, tokenMax int) http.Handler {
	s := storage.NewMemoryStorage()
	ipCfg := entity.LimiterConfig{MaxRequests: ipMax, BlockDuration: 5 * time.Second}
	tokenCfg := entity.LimiterConfig{MaxRequests: tokenMax, BlockDuration: 5 * time.Second}
	limiter := usecase.NewRateLimiter(s, ipCfg, tokenCfg, nil, 1*time.Second)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	return RateLimiterMiddleware(limiter)(handler)
}

func TestMiddlewareAllowsRequest(t *testing.T) {
	handler := newTestHandler(10, 100)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.1.1:12345"
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}
}

func TestMiddlewareBlocksExcessRequests(t *testing.T) {
	handler := newTestHandler(3, 100)

	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "192.168.1.1:12345"
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i+1, rr.Code)
		}
	}

	// 4th request should be blocked
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.1.1:12345"
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("expected status 429, got %d", rr.Code)
	}
}

func TestMiddleware429ResponseBody(t *testing.T) {
	handler := newTestHandler(1, 100)

	// First request: OK
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	// Second request: 429
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	body, _ := io.ReadAll(rr.Body)
	bodyStr := strings.TrimSpace(string(body))

	expected := "you have reached the maximum number of requests or actions allowed within a certain time frame"
	if bodyStr != expected {
		t.Fatalf("expected body %q, got %q", expected, bodyStr)
	}
}

func TestMiddlewareUsesAPIKeyHeader(t *testing.T) {
	// IP limit: 2, Token limit: 10
	handler := newTestHandler(2, 10)

	// Send 5 requests with API_KEY — should all succeed (token limit is 10)
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "192.168.1.1:12345"
		req.Header.Set("API_KEY", "test-token")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d (token limit should be 10)", i+1, rr.Code)
		}
	}
}

func TestMiddlewareIPExtraction(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		xRealIP    string
		xForwarded string
	}{
		{"RemoteAddr", "1.2.3.4:5678", "", ""},
		{"X-Real-IP", "127.0.0.1:5678", "10.0.0.1", ""},
		{"X-Forwarded-For", "127.0.0.1:5678", "", "10.0.0.2, 10.0.0.3"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := newTestHandler(1, 100)

			// First request: OK
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tt.remoteAddr
			if tt.xRealIP != "" {
				req.Header.Set("X-Real-IP", tt.xRealIP)
			}
			if tt.xForwarded != "" {
				req.Header.Set("X-Forwarded-For", tt.xForwarded)
			}
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if rr.Code != http.StatusOK {
				t.Fatalf("expected 200 for first request, got %d", rr.Code)
			}

			// Second request from same IP: should be blocked (limit is 1)
			req = httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tt.remoteAddr
			if tt.xRealIP != "" {
				req.Header.Set("X-Real-IP", tt.xRealIP)
			}
			if tt.xForwarded != "" {
				req.Header.Set("X-Forwarded-For", tt.xForwarded)
			}
			rr = httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if rr.Code != http.StatusTooManyRequests {
				t.Fatalf("expected 429 for second request, got %d", rr.Code)
			}
		})
	}
}
