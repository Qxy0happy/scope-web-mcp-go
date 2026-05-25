package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

const (
	// EnvConfig is the environment variable for overriding the config path.
	EnvConfig = "CC_WEB_MCP_CONFIG"
)

// DefaultConfigPath returns the OS-appropriate default config path.
func DefaultConfigPath() string {
	env := os.Getenv(EnvConfig)
	if env != "" {
		return env
	}
	var base string
	if runtime.GOOS == "windows" {
		base = os.Getenv("APPDATA")
		if base == "" {
			home, _ := os.UserHomeDir()
			base = filepath.Join(home, "AppData", "Roaming")
		}
	} else {
		base = os.Getenv("XDG_CONFIG_HOME")
		if base == "" {
			home, _ := os.UserHomeDir()
			base = filepath.Join(home, ".config")
		}
	}
	return filepath.Join(base, "cc-web-mcp", "config.json")
}

// ResolveConfigPath resolves an explicit or default config path.
func ResolveConfigPath(explicit string) string {
	if explicit != "" {
		return explicit
	}
	return DefaultConfigPath()
}

// LoadFile reads a JSON config file into a raw map.
func LoadFile(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	return cfg, nil
}

// EnsureUserConfig creates the config file if it doesn't exist.
// Returns (path, created, error).
func EnsureUserConfig(path string) (string, bool, error) {
	if _, err := os.Stat(path); err == nil {
		return path, false, nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return path, false, fmt.Errorf("create config dir: %w", err)
	}
	defaultData, _ := DefaultConfigJSON()
	if err := os.WriteFile(path, defaultData, 0644); err != nil {
		return path, false, fmt.Errorf("write config: %w", err)
	}
	return path, true, nil
}

// DefaultConfigJSON returns the embedded default config JSON bytes.
func DefaultConfigJSON() ([]byte, error) {
	// Read from the embedded data directory at runtime
	// In production this would be embedded via go:embed
	return []byte(`{
  "allowed_model_patterns": ["deepseek"],
  "search_providers": ["duckduckgo", "bing", "bing_cn"],
  "allow_fetch_url_for_claude": false,
  "block_native_web_for_allowed_models": true,
  "prefer_technical_sources": true,
  "default_fetch_chars": 10000,
  "max_fetch_chars": 60000,
  "max_search_results": 10,
  "max_brief_sources": 3,
  "brief_chars_per_source": 2500,
  "brief_concurrency": 3,
  "dedupe_domains": true,
  "enable_jina_fallback": true,
  "jina_min_chars": 300,
  "enable_fetch_search_fallback": false,
  "fetch_search_fallback_domains": [],
  "fetch_search_fallback_providers": [],
  "fetch_search_fallback_mode": "exact_or_candidates",
  "max_fetch_search_fallback_results": 3,
  "allow_private_networks": false,
  "cache_ttl_seconds": 1800,
  "search_cache_ttl_seconds": 300,
  "search_backend_cooldown_seconds": 60,
  "search_cooldown_empty_results": true,
  "search_parallel_enabled": false,
  "search_parallel_max_backends": 2,
  "trust_tun_fake_ip_dns": false,
  "trusted_proxy_domains": [],
  "enable_pdf_extract": false
}`), nil
}

// CoalesceStrings returns the first non-empty string, or the default.
func CoalesceStrings(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
