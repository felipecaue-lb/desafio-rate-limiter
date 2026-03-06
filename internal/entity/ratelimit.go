package entity

import "time"

// LimiterConfig armazena a configuracao de rate limiting para uma estrategia especifica (IP ou Token).
type LimiterConfig struct {
	MaxRequests   int
	BlockDuration time.Duration
}
