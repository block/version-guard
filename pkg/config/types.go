package config

import (
	"strings"

	"github.com/pkg/errors"

	"github.com/block/Version-Guard/pkg/eol/endoflife"
)

// ResourcesConfig represents the root configuration structure
type ResourcesConfig struct {
	Version   string           `yaml:"version"`
	Resources []ResourceConfig `yaml:"resources"`
}

// ResourceConfig defines configuration for a single resource type.
//
//nolint:govet // YAML field order chosen for readability of resources.yaml
type ResourceConfig struct {
	ID            string          `yaml:"id"`
	Type          string          `yaml:"type"`
	CloudProvider string          `yaml:"cloud_provider"`
	Inventory     InventoryConfig `yaml:"inventory"`
	EOL           EOLConfig       `yaml:"eol"`

	// Transforms declares per-resource version/engine reshaping.
	// Optional — resources without quirky inventory data omit it
	// entirely and the parser uses raw column values. See
	// transforms.go for the operation set and rationale.
	Transforms TransformsConfig `yaml:"transforms,omitempty"`
}

// InventoryConfig defines inventory source configuration.
//
// Mappings are split into two YAML maps for clarity:
//
//   - RequiredMappings  — every entry MUST be present and non-empty;
//     validated at config load time so YAML typos fail fast at startup
//     instead of mid-scan. Each resource self-declares its required set
//     so we don't carry hardcoded per-resource-type carve-outs in Go.
//
//   - FieldMappings     — optional mappings. Missing values produce
//     empty strings on the typed Resource (for typed keys) or absent
//     entries in Resource.Extra (for non-typed keys).
//
// A given key MUST appear in at most one of the two maps; the loader
// rejects duplicates. The split is purely a UX/documentation aid for
// people reading the YAML — the parser reads the union of both.
type InventoryConfig struct {
	RequiredMappings  map[string]string `yaml:"required_mappings"`
	FieldMappings     map[string]string `yaml:"field_mappings"`
	Source            string            `yaml:"source"`
	NativeTypePattern string            `yaml:"native_type_pattern"`
}

// EOLConfig defines EOL provider configuration.
//
//nolint:govet // YAML field order chosen for readability of resources.yaml
type EOLConfig struct {
	Provider string `yaml:"provider"`
	Product  string `yaml:"product"`
	// ProductByEngine optionally routes specific engines to a different
	// endoflife.date product than Product, which stays the default for
	// every engine not listed. Keys are the resource's engine value after
	// transforms (case-insensitive). Use it when one resource type spans
	// engines that endoflife.date tracks separately.
	ProductByEngine map[string]string                     `yaml:"product_by_engine,omitempty"`
	Schema          string                                `yaml:"schema"`
	Lifecycle       *endoflife.DeclarativeLifecycleConfig `yaml:"lifecycle,omitempty"`
}

// validateProductByEngine rejects blank engines or products and engine keys
// that collide once lower-cased, since routing matches engines
// case-insensitively.
func (e *EOLConfig) validateProductByEngine() error {
	seen := make(map[string]struct{}, len(e.ProductByEngine))
	for engine, product := range e.ProductByEngine {
		key := strings.ToLower(strings.TrimSpace(engine))
		if key == "" {
			return errors.New("eol.product_by_engine has an empty engine")
		}
		if strings.TrimSpace(product) == "" {
			return errors.Errorf("eol.product_by_engine[%q] has an empty product", engine)
		}
		if _, duplicate := seen[key]; duplicate {
			return errors.Errorf("eol.product_by_engine has duplicate engine %q", key)
		}
		seen[key] = struct{}{}
	}
	return nil
}
