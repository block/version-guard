package endoflife

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingClient serves fixed cycles per product and records which products
// were requested.
type recordingClient struct {
	mu        sync.Mutex
	cycles    map[string][]*ProductCycle
	requested []string
}

func (c *recordingClient) GetProductCycles(_ context.Context, product string) (ProductCyclesResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requested = append(c.requested, product)
	return productCyclesResult(c.cycles[product]), nil
}

func newRoutedProvider(client Client, schema string, productByEngine map[string]string) (*EngineRoutedProvider, error) {
	newProvider := func(product string) (*Provider, error) {
		return NewProvider(client, product, schema, 0, nil)
	}
	return NewEngineRoutedProvider(newProvider, "amazon-opensearch", productByEngine)
}

func newOpenSearchClient() *recordingClient {
	return &recordingClient{cycles: map[string][]*ProductCycle{
		"amazon-opensearch": {
			{Cycle: "2.13", ReleaseDate: "2024-05-21", EOL: "2027-11-07", ExtendedSupport: "2028-11-07"},
		},
		"amazon-elasticsearch": {
			{Cycle: "7.10", ReleaseDate: "2021-02-11", EOL: "2027-11-07", ExtendedSupport: "2030-11-07"},
		},
	}}
}

func TestEngineRoutedProvider_GetVersionLifecycle(t *testing.T) {
	tests := []struct {
		name        string
		engine      string
		version     string
		wantProduct string
		wantKnown   bool
	}{
		{name: "routed engine uses its product", engine: "elasticsearch", version: "7.10", wantProduct: "amazon-elasticsearch", wantKnown: true},
		{name: "routed engine prefix match", engine: "elasticsearch", version: "7.10.2", wantProduct: "amazon-elasticsearch", wantKnown: true},
		{name: "engine match is case-insensitive", engine: "Elasticsearch", version: "7.10", wantProduct: "amazon-elasticsearch", wantKnown: true},
		{name: "unlisted engine uses the default product", engine: "opensearch", version: "2.13", wantProduct: "amazon-opensearch", wantKnown: true},
		{name: "routed engine does not see default product cycles", engine: "elasticsearch", version: "2.13", wantProduct: "amazon-elasticsearch"},
		{name: "default engine does not see routed product cycles", engine: "opensearch", version: "7.10", wantProduct: "amazon-opensearch"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newOpenSearchClient()
			provider, err := newRoutedProvider(client, "standard", map[string]string{"elasticsearch": "amazon-elasticsearch"})
			require.NoError(t, err)

			lifecycle, err := provider.GetVersionLifecycle(context.Background(), tt.engine, tt.version)

			require.NoError(t, err)
			assert.Equal(t, []string{tt.wantProduct}, client.requested)
			assert.Equal(t, tt.wantKnown, lifecycle.Version != "", "known lifecycle")
		})
	}
}

func TestEngineRoutedProvider_ListAllVersionsUsesEngineProduct(t *testing.T) {
	client := newOpenSearchClient()
	provider, err := newRoutedProvider(client, "standard", map[string]string{"elasticsearch": "amazon-elasticsearch"})
	require.NoError(t, err)

	versions, err := provider.ListAllVersions(context.Background(), "elasticsearch")

	require.NoError(t, err)
	require.Len(t, versions, 1)
	assert.Equal(t, "7.10", versions[0].Version)
	assert.Equal(t, "elasticsearch", versions[0].Engine)
}

func TestEngineRoutedProvider_EnginesListsDistinctSortedProducts(t *testing.T) {
	provider, err := newRoutedProvider(newOpenSearchClient(), "standard", map[string]string{"elasticsearch": "amazon-elasticsearch", "legacy": "amazon-elasticsearch"})
	require.NoError(t, err)

	assert.Equal(t, []string{"amazon-elasticsearch", "amazon-opensearch"}, provider.Engines())
	assert.Equal(t, providerName, provider.Name())
}

func TestNewEngineRoutedProvider_Errors(t *testing.T) {
	tests := []struct {
		name            string
		schema          string
		productByEngine map[string]string
		wantErr         string
	}{
		{name: "unknown schema", schema: "nope", productByEngine: map[string]string{"a": "b"}, wantErr: "nope"},
		{name: "engines colliding after lower-casing", schema: "standard", productByEngine: map[string]string{"A": "x", "a": "y"}, wantErr: "duplicate engine"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := newRoutedProvider(newOpenSearchClient(), tt.schema, tt.productByEngine)
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}
