package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisStorage struct {
	client *redis.Client
}

func NewRedisStorage(addr, password string, db int) (*RedisStorage, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("falha ao conectar no redis: %w", err)
	}

	return &RedisStorage{client: client}, nil
}

func (r *RedisStorage) Increment(ctx context.Context, key string, window time.Duration) (int64, error) {
	windowID := time.Now().Unix() / int64(window.Seconds())
	counterKey := fmt.Sprintf("count:%s:%d", key, windowID)

	count, err := r.client.Incr(ctx, counterKey).Result()
	if err != nil {
		return 0, fmt.Errorf("falha no redis INCR: %w", err)
	}

	if count == 1 {
		r.client.Expire(ctx, counterKey, window*2)
	}

	return count, nil
}

func (r *RedisStorage) IsBlocked(ctx context.Context, key string) (bool, error) {
	blockKey := "block:" + key
	exists, err := r.client.Exists(ctx, blockKey).Result()
	if err != nil {
		return false, fmt.Errorf("falha no redis EXISTS: %w", err)
	}
	return exists > 0, nil
}

func (r *RedisStorage) Block(ctx context.Context, key string, duration time.Duration) error {
	blockKey := "block:" + key
	err := r.client.Set(ctx, blockKey, "1", duration).Err()
	if err != nil {
		return fmt.Errorf("falha no redis SET: %w", err)
	}
	return nil
}

func (r *RedisStorage) Reset(ctx context.Context, key string) error {
	blockKey := "block:" + key
	r.client.Del(ctx, blockKey)

	// Busca e deleta as chaves de contador usando SCAN para nao bloquear o Redis
	var cursor uint64
	for {
		keys, nextCursor, err := r.client.Scan(ctx, cursor, "count:"+key+":*", 100).Result()
		if err != nil {
			return fmt.Errorf("falha no redis SCAN: %w", err)
		}
		if len(keys) > 0 {
			r.client.Del(ctx, keys...)
		}
		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}

	return nil
}
