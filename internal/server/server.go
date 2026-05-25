package server

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"scope-web-mcp/internal/config"
	"scope-web-mcp/internal/web"
)

// Run starts the MCP stdio server.
func Run() error {
	cfgPath := config.ResolveConfigPath("")
	cfgMap, err := loadConfigMap(cfgPath)
	if err != nil {
		cfgMap = make(map[string]any)
	}
	cfg := configFromMap(cfgMap)
	_ = cfg

	s := server.NewMCPServer(
		"cc-web",
		"0.1.0",
		server.WithToolCapabilities(false),
		server.WithInstructions("cc-web 主要用于 DeepSeek、Qwen、Kimi 等缺少原生 WebSearch/WebFetch 能力的第三方模型。官方 Claude 模型应优先使用内置 WebSearch/WebFetch。"),
	)

	// web_search tool
	webSearchTool := mcp.NewTool("web_search",
		mcp.WithDescription("搜索公开网页；官方 Claude 应使用内置 WebSearch。"),
		mcp.WithString("query", mcp.Required(), mcp.Description("搜索查询")),
		mcp.WithNumber("max_results", mcp.Description("返回结果数量 (1-10)，默认 5")),
		mcp.WithString("region", mcp.Description("地区，默认 wt-wt")),
		mcp.WithString("language", mcp.Description("语言，默认 zh-cn")),
	)
	s.AddTool(webSearchTool, handleWebSearch)

	// fetch_url tool
	fetchURLTool := mcp.NewTool("fetch_url",
		mcp.WithDescription("抓取 http/https URL 正文并转为 Markdown"),
		mcp.WithString("url", mcp.Description("要抓取的 URL")),
		mcp.WithNumber("max_chars", mcp.Description("最大字符数")),
		mcp.WithNumber("start_index", mcp.Description("起始读取位置")),
		mcp.WithString("extract_mode", mcp.Description("提取模式: auto / body / text")),
	)
	s.AddTool(fetchURLTool, handleFetchURL)

	// research_brief tool
	researchBriefTool := mcp.NewTool("research_brief",
		mcp.WithDescription("搜索并抓取少量来源的内容概览"),
		mcp.WithString("query", mcp.Required(), mcp.Description("搜索查询")),
		mcp.WithNumber("max_sources", mcp.Description("最大来源数，默认 3")),
		mcp.WithNumber("max_chars_per_source", mcp.Description("每个来源最大字符数")),
		mcp.WithString("region", mcp.Description("地区")),
		mcp.WithString("language", mcp.Description("语言")),
	)
	s.AddTool(researchBriefTool, handleResearchBrief)

	// health_check tool
	healthCheckTool := mcp.NewTool("health_check",
		mcp.WithDescription("检查 MCP 依赖、配置和网络连通性"),
	)
	s.AddTool(healthCheckTool, handleHealthCheck)

	return server.ServeStdio(s)
}

func handleWebSearch(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	query, _ := request.RequireString("query")
	maxResults := request.GetInt("max_results", 5)
	region := request.GetString("region", "wt-wt")
	language := request.GetString("language", "zh-cn")

	cfg := loadRuntimeConfig()
	result := web.SearchWeb(query, maxResults, region, language, nil, cfg)

	data, _ := json.Marshal(result)
	return mcp.NewToolResultText(string(data)), nil
}

func handleFetchURL(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	url := request.GetString("url", "")
	maxChars := request.GetInt("max_chars", 10000)
	startIndex := request.GetInt("start_index", 0)
	extractMode := request.GetString("extract_mode", "auto")

	cfg := loadRuntimeConfig()
	result, err := web.FetchPage(url, maxChars, startIndex, extractMode, cfg)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	data, _ := json.Marshal(result)
	return mcp.NewToolResultText(string(data)), nil
}

func handleResearchBrief(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	query, _ := request.RequireString("query")
	maxSources := request.GetInt("max_sources", 3)
	maxCharsPerSource := request.GetInt("max_chars_per_source", 2500)
	region := request.GetString("region", "wt-wt")
	language := request.GetString("language", "zh-cn")

	cfg := loadRuntimeConfig()
	searchResult := web.SearchWeb(query, maxSources, region, language, nil, cfg)

	type sourceResult struct {
		URL      string `json:"url"`
		Title    string `json:"title"`
		Markdown string `json:"markdown"`
	}
	var sources []sourceResult
	for i, r := range searchResult.Results {
		if i >= maxSources {
			break
		}
		fetchResult, err := web.FetchPage(r.URL, maxCharsPerSource, 0, "auto", cfg)
		md := ""
		if err == nil {
			md = fetchResult.Markdown
		}
		sources = append(sources, sourceResult{
			URL:      r.URL,
			Title:    r.Title,
			Markdown: md,
		})
	}

	resp := map[string]any{
		"query":   query,
		"sources": sources,
	}
	data, _ := json.Marshal(resp)
	return mcp.NewToolResultText(string(data)), nil
}

func handleHealthCheck(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	cfg := loadRuntimeConfig()
	result := web.CheckHealth(cfg)
	data, _ := json.Marshal(result)
	return mcp.NewToolResultText(string(data)), nil
}

// Config loading helpers

// runtimeConfig is loaded once and cached.
var runtimeConfig web.GlobalWebConfig

func loadRuntimeConfig() web.GlobalWebConfig {
	return runtimeConfig
}

func loadConfigMap(path string) (map[string]any, error) {
	cfg, err := config.LoadFile(path)
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

func configFromMap(m map[string]any) web.GlobalWebConfig {
	cfg := web.DefaultConfig()
	if m == nil {
		return cfg
	}
	if v, ok := m["allowed_model_patterns"]; ok {
		if arr, ok := v.([]any); ok {
			for _, item := range arr {
				cfg.AllowedModelPatterns = append(cfg.AllowedModelPatterns, fmt.Sprint(item))
			}
		}
	}
	if v, ok := m["search_providers"]; ok {
		if arr, ok := v.([]any); ok {
			var providers []string
			for _, item := range arr {
				providers = append(providers, fmt.Sprint(item))
			}
			if len(providers) > 0 {
				cfg.SearchProviders = providers
			}
		}
	}
	if v, ok := m["max_search_results"]; ok {
		if n, ok := v.(float64); ok {
			cfg.MaxSearchResults = int(n)
		}
	}
	if v, ok := m["default_fetch_chars"]; ok {
		if n, ok := v.(float64); ok {
			cfg.DefaultFetchChars = int(n)
		}
	}
	if v, ok := m["allow_private_networks"]; ok {
		if b, ok := v.(bool); ok {
			cfg.AllowPrivateNetworks = b
		}
	}
	if v, ok := m["cache_ttl_seconds"]; ok {
		if n, ok := v.(float64); ok {
			cfg.CacheTTLSeconds = int(n)
		}
	}
	if v, ok := m["search_cache_ttl_seconds"]; ok {
		if n, ok := v.(float64); ok {
			cfg.SearchCacheTTLSeconds = int(n)
		}
	}
	if v, ok := m["search_backend_cooldown_seconds"]; ok {
		if n, ok := v.(float64); ok {
			cfg.SearchBackendCooldownSeconds = int(n)
		}
	}
	// Load remaining config fields
	loadBoolField(m, "allow_fetch_url_for_claude", &cfg.AllowFetchURLForClaude)
	loadBoolField(m, "block_native_web_for_allowed_models", &cfg.BlockNativeWebForAllowedModels)
	loadBoolField(m, "prefer_technical_sources", &cfg.PreferTechnicalSources)
	loadBoolField(m, "enable_jina_fallback", &cfg.EnableJinaFallback)
	loadBoolField(m, "enable_pdf_extract", &cfg.EnablePDFExtract)
	loadBoolField(m, "dedupe_domains", &cfg.DedupeDomains)
	loadBoolField(m, "search_cooldown_empty_results", &cfg.SearchCooldownEmptyResults)
	loadBoolField(m, "search_parallel_enabled", &cfg.SearchParallelEnabled)
	loadBoolField(m, "trust_tun_fake_ip_dns", &cfg.TrustTunFakeIPDNS)
	loadIntField(m, "max_fetch_chars", &cfg.MaxFetchChars)
	loadIntField(m, "max_brief_sources", &cfg.MaxBriefSources)
	loadIntField(m, "brief_chars_per_source", &cfg.BriefCharsPerSource)
	loadIntField(m, "brief_concurrency", &cfg.BriefConcurrency)
	loadIntField(m, "search_parallel_max_backends", &cfg.SearchParallelMaxBackends)
	if v, ok := m["searxng_base_url"].(string); ok {
		cfg.SearxngBaseURL = v
	}
	if v, ok := m["cache_dir"].(string); ok {
		cfg.CacheDir = v
	}

	runtimeConfig = cfg
	return cfg
}

func loadBoolField(m map[string]any, key string, target *bool) {
	if v, ok := m[key]; ok {
		if b, ok := v.(bool); ok {
			*target = b
		}
	}
}

func loadIntField(m map[string]any, key string, target *int) {
	if v, ok := m[key]; ok {
		if n, ok := v.(float64); ok {
			*target = int(n)
		}
	}
}
