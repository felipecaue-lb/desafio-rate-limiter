package web

import (
	"net"
	"net/http"
	"strings"

	"github.com/felipecaue-lb/desafio-rate-limiter/internal/usecase"
)

const blockedMessage = "you have reached the maximum number of requests or actions allowed within a certain time frame"

func RateLimiterMiddleware(limiter *usecase.RateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := extractIP(r)
			token := r.Header.Get("API_KEY")

			allowed, err := limiter.Allow(r.Context(), ip, token)
			if err != nil {
				http.Error(w, "erro interno do servidor", http.StatusInternalServerError)
				return
			}

			if !allowed {
				http.Error(w, blockedMessage, http.StatusTooManyRequests)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func extractIP(r *http.Request) string {
	if ip := r.Header.Get("X-Real-IP"); ip != "" {
		return ip
	}

	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		return strings.TrimSpace(parts[0])
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
