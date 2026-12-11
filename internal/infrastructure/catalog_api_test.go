package infrastructure

import "testing"

func TestLoadCatalogAPIConfigsPerEdition(t *testing.T) {
	t.Setenv("CATALOG_API_5E_ADDR", "api-2014:50051")
	t.Setenv("CATALOG_API_5E_API_KEY", "old-key")
	t.Setenv("CATALOG_API_5E_TLS", "false")
	t.Setenv("CATALOG_API_55E_ADDR", "api-2024:50052")
	t.Setenv("CATALOG_API_55E_API_KEY", "new-key")
	t.Setenv("CATALOG_API_55E_TLS", "true")

	configs := LoadCatalogAPIConfigs()
	if got := configs["5e"]; got.Address != "api-2014:50051" || got.APIKey != "old-key" || got.TLS {
		t.Fatalf("5e config = %#v", got)
	}
	if got := configs["5.5e"]; got.Address != "api-2024:50052" || got.APIKey != "new-key" || !got.TLS {
		t.Fatalf("5.5e config = %#v", got)
	}
}
