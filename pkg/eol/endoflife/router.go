package endoflife

import (
	"context"
	"sort"
	"strings"

	"github.com/pkg/errors"

	"github.com/block/Version-Guard/pkg/types"
)

// EngineRoutedProvider serves one resource type whose engines live in
// different endoflife.date products (for example OpenSearch Service, where
// Elasticsearch 5-7 domains are tracked by amazon-elasticsearch and
// OpenSearch 1.x+ domains by amazon-opensearch). Each call is dispatched to
// the Provider bound to the resource's engine; engines without an explicit
// product use the default Provider.
type EngineRoutedProvider struct {
	fallback *Provider
	byEngine map[string]*Provider
}

// NewEngineRoutedProvider routes engines to the Provider that newProvider
// builds for their product. productByEngine maps engine -> product (keys are
// matched case-insensitively); engines it does not list use defaultProduct.
// newProvider is called once per distinct product, so engines that share a
// product share its provider and cache.
func NewEngineRoutedProvider(
	newProvider func(product string) (*Provider, error),
	defaultProduct string,
	productByEngine map[string]string,
) (*EngineRoutedProvider, error) {
	providers := make(map[string]*Provider)
	providerFor := func(product string) (*Provider, error) {
		if provider, ok := providers[product]; ok {
			return provider, nil
		}
		provider, err := newProvider(product)
		if err != nil {
			return nil, err
		}
		providers[product] = provider
		return provider, nil
	}

	fallback, err := providerFor(defaultProduct)
	if err != nil {
		return nil, err
	}
	byEngine := make(map[string]*Provider, len(productByEngine))
	for engine, product := range productByEngine {
		engine = strings.ToLower(strings.TrimSpace(engine))
		if _, duplicate := byEngine[engine]; duplicate {
			return nil, errors.Errorf("duplicate engine %q in product_by_engine", engine)
		}
		provider, err := providerFor(product)
		if err != nil {
			return nil, err
		}
		byEngine[engine] = provider
	}
	return &EngineRoutedProvider{fallback: fallback, byEngine: byEngine}, nil
}

// Name returns the name of this provider.
func (r *EngineRoutedProvider) Name() string {
	return providerName
}

// Engines returns the distinct endoflife.date products this provider reads,
// sorted, mirroring Provider.Engines.
func (r *EngineRoutedProvider) Engines() []string {
	products := map[string]struct{}{r.fallback.product: {}}
	for _, provider := range r.byEngine {
		products[provider.product] = struct{}{}
	}
	engines := make([]string, 0, len(products))
	for product := range products {
		engines = append(engines, product)
	}
	sort.Strings(engines)
	return engines
}

// GetVersionLifecycle resolves the version against the product for engine.
func (r *EngineRoutedProvider) GetVersionLifecycle(ctx context.Context, engine, version string) (*types.VersionLifecycle, error) {
	return r.providerFor(engine).GetVersionLifecycle(ctx, engine, version)
}

// ListAllVersions lists the cycles of the product for engine.
func (r *EngineRoutedProvider) ListAllVersions(ctx context.Context, engine string) ([]*types.VersionLifecycle, error) {
	return r.providerFor(engine).ListAllVersions(ctx, engine)
}

func (r *EngineRoutedProvider) providerFor(engine string) *Provider {
	if provider, ok := r.byEngine[strings.ToLower(strings.TrimSpace(engine))]; ok {
		return provider
	}
	return r.fallback
}
