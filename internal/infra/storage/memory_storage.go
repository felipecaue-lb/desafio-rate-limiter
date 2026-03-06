package storage

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type MemoryStorage struct {
	mu       sync.Mutex
	counters map[string]int64
	blocks   map[string]time.Time
}

func NewMemoryStorage() *MemoryStorage {
	return &MemoryStorage{
		counters: make(map[string]int64),
		blocks:   make(map[string]time.Time),
	}
}

func (m *MemoryStorage) Increment(_ context.Context, key string, window time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	windowID := time.Now().Unix() / int64(window.Seconds())
	counterKey := fmt.Sprintf("%s:%d", key, windowID)

	m.counters[counterKey]++
	return m.counters[counterKey], nil
}

func (m *MemoryStorage) IsBlocked(_ context.Context, key string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	blockKey := "block:" + key
	expiresAt, exists := m.blocks[blockKey]
	if !exists {
		return false, nil
	}

	if time.Now().After(expiresAt) {
		delete(m.blocks, blockKey)
		return false, nil
	}

	return true, nil
}

func (m *MemoryStorage) Block(_ context.Context, key string, duration time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	blockKey := "block:" + key
	m.blocks[blockKey] = time.Now().Add(duration)
	return nil
}

func (m *MemoryStorage) Reset(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Remove todas as chaves de contador que correspondem ao prefixo da chave
	for k := range m.counters {
		if len(k) >= len(key) && k[:len(key)] == key {
			delete(m.counters, k)
		}
	}

	blockKey := "block:" + key
	delete(m.blocks, blockKey)

	return nil
}
