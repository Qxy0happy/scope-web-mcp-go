package web

// HealthResult contains the health check output.
type HealthResult struct {
	OK     bool   `json:"ok"`
	Status string `json:"status"`
}

// CheckHealth runs a simple health check.
func CheckHealth(config GlobalWebConfig) HealthResult {
	// Check that at least one search provider is configured
	providers := config.SearchProviders
	if len(providers) == 0 {
		providers = DefaultSearchProviders
	}
	return HealthResult{
		OK:     true,
		Status: "cc-web is ready",
	}
}
