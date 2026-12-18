package endoflife

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/block/Version-Guard/pkg/types"
)

func providerWithCycles(t *testing.T, cycles ...*ProductCycle) *Provider {
	t.Helper()
	provider, err := NewProvider(&MockClient{
		GetProductCyclesFunc: func(context.Context, string) (ProductCyclesResult, error) {
			return productCyclesResult(cycles), nil
		},
	}, "example-product", "standard", 0, nil)
	require.NoError(t, err)
	return provider
}

func TestProvider_GetVersionLifecycle_PredatesOldestCycle(t *testing.T) {
	auroraPostgres := []*ProductCycle{
		{Cycle: "12", ReleaseDate: "2019-11-26", EOL: "2025-02-28", ExtendedSupport: "2028-02-29"},
		{Cycle: "11", ReleaseDate: "2018-11-20", EOL: "2024-02-29", ExtendedSupport: "2027-03-31"},
		{Cycle: "13", ReleaseDate: "2021-02-24", EOL: "2026-02-28", ExtendedSupport: "2029-02-28"},
	}
	tests := []struct {
		name         string
		version      string
		wantVersion  string
		wantCause    types.LifecycleUnknownCause
		cycles       []*ProductCycle
		wantPredated bool
	}{
		{name: "major below the oldest cycle is EOL", cycles: auroraPostgres, version: "10.7", wantPredated: true, wantVersion: "10.7"},
		{name: "bare major below the oldest cycle is EOL", cycles: auroraPostgres, version: "9", wantPredated: true, wantVersion: "9"},
		{name: "oldest cycle itself still matches", cycles: auroraPostgres, version: "11.9", wantVersion: "11"},
		{
			name:      "same major as oldest cycle stays unknown",
			cycles:    []*ProductCycle{{Cycle: "5.7", ReleaseDate: "2015-10-21", EOL: "2024-02-29"}, {Cycle: "8.0", ReleaseDate: "2018-04-19", EOL: "2026-07-31"}},
			version:   "5.6.1",
			wantCause: types.LifecycleUnknownCauseCycleNotFound,
		},
		{
			name:      "version above all cycles stays unknown",
			cycles:    auroraPostgres,
			version:   "19.1",
			wantCause: types.LifecycleUnknownCauseCycleNotFound,
		},
		{
			name:      "non-numeric version stays unknown",
			cycles:    auroraPostgres,
			version:   "unknown",
			wantCause: types.LifecycleUnknownCauseCycleNotFound,
		},
		{
			name:      "product with non-numeric cycles is never inferred",
			cycles:    []*ProductCycle{{Cycle: "python3.12", ReleaseDate: "2023-10-02", EOL: "2028-10-31"}, {Cycle: "2", ReleaseDate: "2020-01-01", EOL: "2025-01-01"}},
			version:   "1.5",
			wantCause: types.LifecycleUnknownCauseCycleNotFound,
		},
		{
			name:      "product with a malformed cycle is never inferred",
			cycles:    []*ProductCycle{{Cycle: "11", ReleaseDate: "2018-11-20", EOL: "not-a-date"}, {Cycle: "12", ReleaseDate: "2019-11-26", EOL: "2025-02-28"}},
			version:   "10.7",
			wantCause: types.LifecycleUnknownCauseCycleNotFound,
		},
		{
			name:      "product without cycles is never inferred",
			version:   "10.7",
			wantCause: types.LifecycleUnknownCauseCycleNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider := providerWithCycles(t, tt.cycles...)

			lifecycle, err := provider.GetVersionLifecycle(context.Background(), "aurora-postgresql", tt.version)

			require.NoError(t, err)
			assert.Equal(t, tt.wantVersion, lifecycle.Version)
			assert.Equal(t, tt.wantCause, lifecycle.UnknownCause)
			assert.Equal(t, tt.wantPredated, lifecycle.IsEOL)
			if tt.wantPredated {
				assert.Equal(t, "11", lifecycle.OldestTrackedMajor)
				assert.False(t, lifecycle.IsSupported)
				assert.Equal(t, "aurora-postgresql", lifecycle.Engine)
				assert.Equal(t, types.LifecycleDataSourceEndOfLifeDate, lifecycle.DataSource)
			} else {
				assert.Empty(t, lifecycle.OldestTrackedMajor)
			}
		})
	}
}

func TestProvider_GetVersionLifecycle_ProductNotFoundIsNotPredated(t *testing.T) {
	provider, err := NewProvider(&MockClient{
		GetProductCyclesFunc: func(context.Context, string) (ProductCyclesResult, error) {
			return ProductCyclesResult{}, ErrProductNotFound
		},
	}, "missing-product", "standard", 0, nil)
	require.NoError(t, err)

	lifecycle, err := provider.GetVersionLifecycle(context.Background(), "engine", "1.0")

	require.NoError(t, err)
	assert.Empty(t, lifecycle.Version)
	assert.False(t, lifecycle.IsEOL)
	assert.Equal(t, types.LifecycleUnknownCauseProductNotFound, lifecycle.UnknownCause)
}

func TestMajorVersion(t *testing.T) {
	tests := []struct {
		version string
		want    int
		wantOK  bool
	}{
		{version: "10.7", want: 10, wantOK: true},
		{version: "11.22-rds.20250508", want: 11, wantOK: true},
		{version: " 7 ", want: 7, wantOK: true},
		{version: "python3.12"},
		{version: "k8s-1.33"},
		{version: "+5.1"},
		{version: "-1.0"},
		{version: ""},
	}

	for _, tt := range tests {
		t.Run(tt.version, func(t *testing.T) {
			got, ok := majorVersion(tt.version)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}
