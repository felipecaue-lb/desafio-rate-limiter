package storage

import (
	"context"
	"time"
)

// Storage define a estrategia de persistencia para o rate limiting (Strategy Pattern).
// Implementacoes podem ser Redis, in-memory, DynamoDB, etc.
type Storage interface {
	// Increment incrementa o contador de requisicoes para uma chave dentro da janela de tempo.
	// Retorna a contagem atual apos o incremento.
	Increment(ctx context.Context, key string, window time.Duration) (int64, error)

	// IsBlocked verifica se uma chave esta atualmente bloqueada.
	IsBlocked(ctx context.Context, key string) (bool, error)

	// Block marca uma chave como bloqueada pela duracao informada.
	Block(ctx context.Context, key string, duration time.Duration) error

	// Reset remove todos os dados de rate limit de uma chave (contadores e bloqueio).
	Reset(ctx context.Context, key string) error
}
