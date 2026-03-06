package usecase

import (
	"context"
	"time"

	"github.com/felipecaue-lb/desafio-rate-limiter/internal/entity"
	"github.com/felipecaue-lb/desafio-rate-limiter/internal/infra/storage"
)

type RateLimiter struct {
	storage            storage.Storage
	ipConfig           entity.LimiterConfig
	defaultTokenConfig entity.LimiterConfig
	tokenConfigs       map[string]entity.LimiterConfig
	windowDuration     time.Duration
}

func NewRateLimiter(
	storage storage.Storage,
	ipConfig entity.LimiterConfig,
	defaultTokenConfig entity.LimiterConfig,
	tokenConfigs map[string]entity.LimiterConfig,
	windowDuration time.Duration,
) *RateLimiter {
	if tokenConfigs == nil {
		tokenConfigs = make(map[string]entity.LimiterConfig)
	}
	return &RateLimiter{
		storage:            storage,
		ipConfig:           ipConfig,
		defaultTokenConfig: defaultTokenConfig,
		tokenConfigs:       tokenConfigs,
		windowDuration:     windowDuration,
	}
}

// Allow verifica se uma requisicao e permitida com base nos limites de IP ou token.
// Quando um token esta presente, os limites do token tem precedencia sobre os do IP.
func (r *RateLimiter) Allow(ctx context.Context, ip string, token string) (bool, error) {
	var key string
	var limiterConfig entity.LimiterConfig

	if token != "" {
		key = "token:" + token
		cfg, exists := r.tokenConfigs[token]
		if exists {
			limiterConfig = cfg
		} else {
			limiterConfig = r.defaultTokenConfig
		}
	} else {
		key = "ip:" + ip
		limiterConfig = r.ipConfig
	}

	blocked, err := r.storage.IsBlocked(ctx, key)
	if err != nil {
		return false, err
	}
	if blocked {
		return false, nil
	}

	count, err := r.storage.Increment(ctx, key, r.windowDuration)
	if err != nil {
		return false, err
	}

	if count > int64(limiterConfig.MaxRequests) {
		// Reseta os contadores primeiro, depois bloqueia. Isso garante que apos o periodo
		// de bloqueio expirar, o cliente recomeca com o contador limpo.
		r.storage.Reset(ctx, key)
		if err := r.storage.Block(ctx, key, limiterConfig.BlockDuration); err != nil {
			return false, err
		}
		return false, nil
	}

	return true, nil
}
