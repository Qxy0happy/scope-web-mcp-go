package web

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Cache manages disk-based JSON caching with TTL.
type Cache struct {
	Dir       string
	TTLSecond int
}

// Key generates a deterministic cache key from structured data.
func (c *Cache) Key(parts map[string]any) string {
	data, _ := json.Marshal(parts)
	hash := sha256.Sum256(data)
	return fmt.Sprintf("%x", hash)
}

// Get retrieves cached data if still fresh.
func (c *Cache) Get(key string) (map[string]any, error) {
	if c.TTLSecond <= 0 {
		return nil, fmt.Errorf("cache disabled")
	}
	path := filepath.Join(c.Dir, key+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var entry struct {
		CachedAt float64              `json:"cached_at"`
		Data     map[string]any       `json:"data,omitempty"`
	}
	if err := json.Unmarshal(data, &entry); err != nil {
		return nil, err
	}
	if time.Now().Unix() - int64(entry.CachedAt) > int64(c.TTLSecond) {
		os.Remove(path)
		return nil, fmt.Errorf("cache expired")
	}
	return entry.Data, nil
}

// Set stores data in the cache.
func (c *Cache) Set(key string, data map[string]any) error {
	if c.TTLSecond <= 0 {
		return nil
	}
	entry := struct {
		CachedAt float64        `json:"cached_at"`
		Data     map[string]any `json:"data,omitempty"`
	}{
		CachedAt: float64(time.Now().Unix()),
		Data:     data,
	}
	path := filepath.Join(c.Dir, key+".json")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	bytes, _ := json.Marshal(entry)
	return os.WriteFile(path, bytes, 0644)
}
