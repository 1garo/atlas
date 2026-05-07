package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr        string
	RedisAddr       string
	RedisPassword   string
	RedisDB         int
	QueueName       string
	MaxRetries      int
	BackoffBase     time.Duration
	BackoffMax      time.Duration
	ReclaimInterval time.Duration
}

func Load() Config {
	return Config{
		HTTPAddr:        getenv("HTTP_ADDR", ":8080"),
		RedisAddr:       getenv("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:   getenv("REDIS_PASSWORD", ""),
		RedisDB:         getenvInt("REDIS_DB", 0),
		QueueName:       getenv("QUEUE_NAME", "atlas:jobs"),
		MaxRetries:      getenvInt("MAX_RETRIES", 3),
		BackoffBase:     getenvDurationMS("BACKOFF_BASE_MS", 500),
		BackoffMax:      getenvDurationMS("BACKOFF_MAX_MS", 5000),
		ReclaimInterval: getenvDurationMS("RECLAIM_INTERVAL_MS", 1000),
	}
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getenvDurationMS(key string, def int) time.Duration {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return time.Duration(n) * time.Millisecond
		}
	}
	return time.Duration(def) * time.Millisecond
}
