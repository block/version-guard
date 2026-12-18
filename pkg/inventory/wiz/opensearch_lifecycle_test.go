package wiz

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/block/Version-Guard/pkg/config"
	"github.com/block/Version-Guard/pkg/eol/endoflife"
)

// productCyclesClient serves cycles per endoflife.date product and records
// which products were requested. Cycles mirror the real feeds: Elasticsearch
// and OpenSearch both carry a 2.3 cycle, but with different release dates.
type productCyclesClient struct {
	requested []string
}

func (c *productCyclesClient) GetProductCycles(_ context.Context, product string) (endoflife.ProductCyclesResult, error) {
	c.requested = append(c.requested, product)
	cycles := map[string][]*endoflife.ProductCycle{
		"amazon-elasticsearch": {
			{Cycle: "7.10", ReleaseDate: "2021-04-21", EOL: "2027-11-07", ExtendedSupport: "2030-11-07"},
			{Cycle: "2.3", ReleaseDate: "2016-07-27", EOL: "2025-11-07", ExtendedSupport: "2027-11-07"},
			{Cycle: "1.5", ReleaseDate: "2015-10-01", EOL: "2025-11-07", ExtendedSupport: "2027-11-07"},
		},
		"amazon-opensearch": {
			{Cycle: "2.13", ReleaseDate: "2024-05-21", EOL: "2027-11-07", ExtendedSupport: "2028-11-07"},
			{Cycle: "2.3", ReleaseDate: "2022-11-15", EOL: "2025-11-07", ExtendedSupport: "2027-11-07"},
			{Cycle: "1.3", ReleaseDate: "2022-08-16", EOL: "2027-11-07", ExtendedSupport: "2030-11-07"},
		},
	}[product]
	return endoflife.ProductCyclesResult{Cycles: cycles, FetchedAt: time.Now()}, nil
}

// TestOpenSearchInventoryToLifecycleLookup pushes raw Wiz version strings
// through the embedded opensearch resource config end to end: inventory row
// parsing (engine and version transforms), then the engine-routed lifecycle
// lookup the detection workflow performs with Resource.Engine and
// Resource.CurrentVersion. Elasticsearch 1.x/2.x share major numbers with
// OpenSearch, so only the raw version prefix can pick the right product.
func TestOpenSearchInventoryToLifecycleLookup(t *testing.T) {
	cfg, err := config.LoadResourcesConfig("")
	require.NoError(t, err)
	var resourceCfg *config.ResourceConfig
	for i := range cfg.Resources {
		if cfg.Resources[i].ID == "opensearch" {
			resourceCfg = &cfg.Resources[i]
		}
	}
	require.NotNil(t, resourceCfg)

	source := NewGenericInventorySource(&Client{}, resourceCfg, nil, nil)
	cols := buildColumnIndex([]string{"externalId", "versionDetails.version"})

	tests := []struct {
		name            string
		rawVersion      string
		wantEngine      string
		wantVersion     string
		wantProduct     string
		wantReleaseDate string
	}{
		{name: "Elasticsearch 1.5", rawVersion: "Elasticsearch_1.5", wantEngine: "elasticsearch", wantVersion: "1.5", wantProduct: "amazon-elasticsearch", wantReleaseDate: "2015-10-01"},
		{name: "Elasticsearch 2.3", rawVersion: "Elasticsearch_2.3", wantEngine: "elasticsearch", wantVersion: "2.3", wantProduct: "amazon-elasticsearch", wantReleaseDate: "2016-07-27"},
		{name: "Elasticsearch 7.10", rawVersion: "Elasticsearch_7.10", wantEngine: "elasticsearch", wantVersion: "7.10", wantProduct: "amazon-elasticsearch", wantReleaseDate: "2021-04-21"},
		{name: "OpenSearch 2.3", rawVersion: "OpenSearch_2.3", wantEngine: "opensearch", wantVersion: "2.3", wantProduct: "amazon-opensearch", wantReleaseDate: "2022-11-15"},
		{name: "OpenSearch 1.3", rawVersion: "OpenSearch_1.3", wantEngine: "opensearch", wantVersion: "1.3", wantProduct: "amazon-opensearch", wantReleaseDate: "2022-08-16"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resource, err := source.parseResourceRow(context.Background(), cols,
				[]string{"arn:aws:es:us-west-2:123456789012:domain/search", tt.rawVersion})
			require.NoError(t, err)
			require.NotNil(t, resource)
			assert.Equal(t, tt.wantEngine, resource.Engine)
			assert.Equal(t, tt.wantVersion, resource.CurrentVersion)

			client := &productCyclesClient{}
			newProvider := func(product string) (*endoflife.Provider, error) {
				return endoflife.NewProviderWithLifecycle(client, product, resourceCfg.EOL.Schema, resourceCfg.EOL.Lifecycle, 0, nil)
			}
			provider, err := endoflife.NewEngineRoutedProvider(newProvider, resourceCfg.EOL.Product, resourceCfg.EOL.ProductByEngine)
			require.NoError(t, err)

			lifecycle, err := provider.GetVersionLifecycle(context.Background(), resource.Engine, resource.CurrentVersion)

			require.NoError(t, err)
			assert.Equal(t, []string{tt.wantProduct}, client.requested)
			assert.Equal(t, tt.wantVersion, lifecycle.Version, "version must match a cycle, not resolve to UNKNOWN")
			assert.Empty(t, lifecycle.UnknownCause)
			require.NotNil(t, lifecycle.ReleaseDate)
			assert.Equal(t, tt.wantReleaseDate, lifecycle.ReleaseDate.Format("2006-01-02"),
				"lifecycle must come from the cycle of the matching product")
		})
	}
}
