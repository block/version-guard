package config

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/block/Version-Guard/pkg/eol/endoflife"
)

func TestEOLConfig_ValidateProductByEngine(t *testing.T) {
	tests := []struct {
		name            string
		productByEngine map[string]string
		wantErr         string
	}{
		{name: "valid mapping", productByEngine: map[string]string{"elasticsearch": "amazon-elasticsearch"}},
		{name: "empty engine", productByEngine: map[string]string{" ": "amazon-elasticsearch"}, wantErr: "empty engine"},
		{name: "empty product", productByEngine: map[string]string{"elasticsearch": " "}, wantErr: "empty product"},
		{name: "engines differing only by case", productByEngine: map[string]string{"Elasticsearch": "a", "elasticsearch": "b"}, wantErr: "duplicate engine"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			eolConfig := EOLConfig{Product: "amazon-opensearch", ProductByEngine: tt.productByEngine}

			err := eolConfig.validateProductByEngine()

			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestLoadResourcesConfig_EmbeddedOpenSearchRoutesElasticsearch(t *testing.T) {
	cfg, err := LoadResourcesConfig("")
	require.NoError(t, err)

	var opensearch *ResourceConfig
	for i := range cfg.Resources {
		if cfg.Resources[i].ID == "opensearch" {
			opensearch = &cfg.Resources[i]
		}
	}
	require.NotNil(t, opensearch)

	engines := opensearch.Transforms.Engine.FromVersionPrefix
	require.NotNil(t, engines)
	assert.Equal(t, "amazon-opensearch", opensearch.EOL.Product, "OpenSearch stays the default product")
	engine := engines.Prefixes["Elasticsearch_"]
	assert.Equal(t, "amazon-elasticsearch", opensearch.EOL.ProductByEngine[engine],
		"the Elasticsearch_ prefix maps to engine %q which must route to amazon-elasticsearch", engine)
	assert.NotContains(t, opensearch.EOL.ProductByEngine, engines.Prefixes["OpenSearch_"],
		"the OpenSearch engine must keep resolving against the default product")
	assert.NotContains(t, opensearch.EOL.ProductByEngine, engines.Default,
		"the default engine must keep resolving against the default product")
}

// openSearchCycleClient serves one cycle per OpenSearch Service product and
// records the products requested.
type openSearchCycleClient struct {
	requested []string
}

func (c *openSearchCycleClient) GetProductCycles(_ context.Context, product string) (endoflife.ProductCyclesResult, error) {
	c.requested = append(c.requested, product)
	cycles := map[string][]*endoflife.ProductCycle{
		"amazon-elasticsearch": {{Cycle: "7.10", ReleaseDate: "2021-02-11", EOL: "2027-11-07", ExtendedSupport: "2030-11-07"}},
		"amazon-opensearch":    {{Cycle: "2.13", ReleaseDate: "2024-05-21", EOL: "2027-11-07", ExtendedSupport: "2028-11-07"}},
	}[product]
	return endoflife.ProductCyclesResult{Cycles: cycles, FetchedAt: time.Now()}, nil
}

func TestEmbeddedOpenSearchConfigResolvesEnginesAgainstTheirProducts(t *testing.T) {
	cfg, err := LoadResourcesConfig("")
	require.NoError(t, err)
	var eolConfig EOLConfig
	for i := range cfg.Resources {
		if cfg.Resources[i].ID == "opensearch" {
			eolConfig = cfg.Resources[i].EOL
		}
	}
	require.NotEmpty(t, eolConfig.Product)

	tests := []struct {
		name        string
		engine      string
		version     string
		wantProduct string
	}{
		{name: "Elasticsearch 7.10 resolves against amazon-elasticsearch", engine: "elasticsearch", version: "7.10", wantProduct: "amazon-elasticsearch"},
		{name: "OpenSearch 2.x resolves against amazon-opensearch", engine: "opensearch", version: "2.13", wantProduct: "amazon-opensearch"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &openSearchCycleClient{}
			newProvider := func(product string) (*endoflife.Provider, error) {
				return endoflife.NewProviderWithLifecycle(client, product, eolConfig.Schema, eolConfig.Lifecycle, 0, nil)
			}
			provider, err := endoflife.NewEngineRoutedProvider(newProvider, eolConfig.Product, eolConfig.ProductByEngine)
			require.NoError(t, err)

			lifecycle, err := provider.GetVersionLifecycle(context.Background(), tt.engine, tt.version)

			require.NoError(t, err)
			assert.Equal(t, []string{tt.wantProduct}, client.requested)
			assert.Equal(t, tt.version, lifecycle.Version, "version must match a known cycle, not UNKNOWN")
		})
	}
}
