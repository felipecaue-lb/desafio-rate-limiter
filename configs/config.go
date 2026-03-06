package configs

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	RedisAddr     string
	RedisPassword string
	RedisDB       int

	IPMaxRequests   int
	IPBlockDuration time.Duration

	TokenMaxRequests   int
	TokenBlockDuration time.Duration

	// TokenConfigs mapeia tokens especificos para seus limites individuais de requisicoes.
	TokenConfigs map[string]int

	RateLimitWindow time.Duration

	WebServerPort string
}

func LoadConfig(path string) (*Config, error) {
	viper.SetConfigFile(path + "/.env")
	viper.SetConfigType("env")
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil {
		// Arquivo .env ausente e ok — usa env vars do sistema e defaults.
		// Qualquer outro erro (parsing invalido, permissao, etc) interrompe a aplicacao.
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("erro ao ler arquivo .env: %w", err)
		}
	}

	redisDB, err := strconv.Atoi(getEnvOrDefault("REDIS_DB", "0"))
	if err != nil {
		return nil, fmt.Errorf("REDIS_DB invalido: %w", err)
	}

	ipMax, err := strconv.Atoi(getEnvOrDefault("RATE_LIMIT_IP_MAX", "10"))
	if err != nil {
		return nil, fmt.Errorf("RATE_LIMIT_IP_MAX invalido: %w", err)
	}

	ipBlockSec, err := strconv.Atoi(getEnvOrDefault("RATE_LIMIT_IP_BLOCK_DURATION", "300"))
	if err != nil {
		return nil, fmt.Errorf("RATE_LIMIT_IP_BLOCK_DURATION invalido: %w", err)
	}

	tokenMax, err := strconv.Atoi(getEnvOrDefault("RATE_LIMIT_TOKEN_MAX", "100"))
	if err != nil {
		return nil, fmt.Errorf("RATE_LIMIT_TOKEN_MAX invalido: %w", err)
	}

	tokenBlockSec, err := strconv.Atoi(getEnvOrDefault("RATE_LIMIT_TOKEN_BLOCK_DURATION", "300"))
	if err != nil {
		return nil, fmt.Errorf("RATE_LIMIT_TOKEN_BLOCK_DURATION invalido: %w", err)
	}

	windowSec, err := strconv.Atoi(getEnvOrDefault("RATE_LIMIT_WINDOW", "1"))
	if err != nil {
		return nil, fmt.Errorf("RATE_LIMIT_WINDOW invalido: %w", err)
	}

	tokenConfigs := parseTokenConfigs()

	return &Config{
		RedisAddr:          getEnvOrDefault("REDIS_ADDR", "redis:6379"),
		RedisPassword:      getEnvOrDefault("REDIS_PASSWORD", ""),
		RedisDB:            redisDB,
		IPMaxRequests:      ipMax,
		IPBlockDuration:    time.Duration(ipBlockSec) * time.Second,
		TokenMaxRequests:   tokenMax,
		TokenBlockDuration: time.Duration(tokenBlockSec) * time.Second,
		TokenConfigs:       tokenConfigs,
		RateLimitWindow:    time.Duration(windowSec) * time.Second,
		WebServerPort:      getEnvOrDefault("WEB_SERVER_PORT", "8080"),
	}, nil
}

func getEnvOrDefault(key, defaultValue string) string {
	if value := viper.GetString(key); value != "" {
		return value
	}
	return defaultValue
}

// parseTokenConfigs busca tokens com limites customizados nas variaveis de ambiente.
//
// Para cadastrar um token com limite proprio, adicione uma env var assim:
//
//	RATE_LIMIT_TOKEN_meu-token=200   -> token "meu-token" com limite de 200 req/s
//	RATE_LIMIT_TOKEN_premium=500     -> token "premium" com limite de 500 req/s
//
// Tokens que nao tiverem env var propria usam o limite default (RATE_LIMIT_TOKEN_MAX).
// As variaveis RATE_LIMIT_TOKEN_MAX e RATE_LIMIT_TOKEN_BLOCK_DURATION sao ignoradas
// aqui pois sao configuracoes globais, nao tokens.
func parseTokenConfigs() map[string]int {
	configs := make(map[string]int)
	excludeKeys := map[string]bool{
		"RATE_LIMIT_TOKEN_MAX":            true,
		"RATE_LIMIT_TOKEN_BLOCK_DURATION": true,
	}

	for _, env := range os.Environ() {
		parts := strings.SplitN(env, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := parts[0]
		value := parts[1]

		if !strings.HasPrefix(key, "RATE_LIMIT_TOKEN_") || excludeKeys[key] {
			continue
		}

		token := strings.TrimPrefix(key, "RATE_LIMIT_TOKEN_")
		if token == "" {
			continue
		}

		maxRequests, err := strconv.Atoi(value)
		if err != nil {
			continue
		}
		configs[token] = maxRequests
	}

	return configs
}
