package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/felipecaue-lb/desafio-rate-limiter/configs"
	"github.com/felipecaue-lb/desafio-rate-limiter/internal/entity"
	"github.com/felipecaue-lb/desafio-rate-limiter/internal/infra/storage"
	"github.com/felipecaue-lb/desafio-rate-limiter/internal/infra/web"
	"github.com/felipecaue-lb/desafio-rate-limiter/internal/usecase"
	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

func main() {
	cfg, err := configs.LoadConfig(".")
	if err != nil {
		log.Fatalf("falha ao carregar configuracao: %v", err)
	}

	redisStorage, err := storage.NewRedisStorage(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		log.Fatalf("falha ao conectar no redis: %v", err)
	}

	ipConfig := entity.LimiterConfig{
		MaxRequests:   cfg.IPMaxRequests,
		BlockDuration: cfg.IPBlockDuration,
	}

	defaultTokenConfig := entity.LimiterConfig{
		MaxRequests:   cfg.TokenMaxRequests,
		BlockDuration: cfg.TokenBlockDuration,
	}

	tokenConfigs := make(map[string]entity.LimiterConfig)
	for token, maxRequests := range cfg.TokenConfigs {
		tokenConfigs[token] = entity.LimiterConfig{
			MaxRequests:   maxRequests,
			BlockDuration: cfg.TokenBlockDuration,
		}
	}

	limiter := usecase.NewRateLimiter(redisStorage, ipConfig, defaultTokenConfig, tokenConfigs, cfg.RateLimitWindow)

	router := chi.NewRouter()
	router.Use(chimiddleware.Logger)
	router.Use(chimiddleware.Recoverer)
	router.Use(web.RateLimiterMiddleware(limiter))

	router.Get("/", web.Handler)

	addr := fmt.Sprintf(":%s", cfg.WebServerPort)
	server := &http.Server{
		Addr:    addr,
		Handler: router,
	}

	go func() {
		log.Printf("iniciando servidor na porta %s", addr)
		log.Printf("config rate limit - IP: %d req/s, Token default: %d req/s, bloqueio IP: %s, bloqueio Token: %s",
			cfg.IPMaxRequests, cfg.TokenMaxRequests, cfg.IPBlockDuration, cfg.TokenBlockDuration)
		if len(cfg.TokenConfigs) > 0 {
			log.Printf("tokens com limites individuais: %v", cfg.TokenConfigs)
		}
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("erro no servidor: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("desligando servidor...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("servidor forcado a desligar: %v", err)
	}

	log.Println("servidor parado")
}
