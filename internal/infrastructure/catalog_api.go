package infrastructure

import "strings"

type CatalogAPIConfig struct {
	Address string
	APIKey  string
	TLS     bool
}

func LoadCatalogAPIConfigs() map[string]CatalogAPIConfig {
	return map[string]CatalogAPIConfig{
		"5e": {
			Address: getEnv("CATALOG_API_5E_ADDR", ""),
			APIKey:  getEnv("CATALOG_API_5E_API_KEY", ""),
			TLS:     strings.EqualFold(getEnv("CATALOG_API_5E_TLS", "false"), "true"),
		},
		"5.5e": {
			Address: getEnv("CATALOG_API_55E_ADDR", ""),
			APIKey:  getEnv("CATALOG_API_55E_API_KEY", ""),
			TLS:     strings.EqualFold(getEnv("CATALOG_API_55E_TLS", "false"), "true"),
		},
	}
}
