package endoflife

import (
	"strconv"
	"strings"

	"github.com/block/Version-Guard/pkg/types"
)

// oldestTrackedMajor returns the lowest major version among the product's
// cycles, or nil when "older than every tracked cycle" cannot be decided
// safely: the product has no cycles, a cycle was skipped as malformed, or
// any cycle is not identified by a numeric major (for example Lambda
// runtimes such as "python3.8").
func oldestTrackedMajor(versions []*types.VersionLifecycle, malformedCycles []string) *int {
	if len(versions) == 0 || len(malformedCycles) > 0 {
		return nil
	}
	var oldest *int
	for _, lifecycle := range versions {
		major, ok := majorVersion(lifecycle.Version)
		if !ok {
			return nil
		}
		if oldest == nil || major < *oldest {
			oldest = &major
		}
	}
	return oldest
}

// majorVersion parses the segment before the first "." as a non-negative
// integer ("10.7" -> 10, "11.22-rds.20250508" -> 11, "7" -> 7).
func majorVersion(version string) (int, bool) {
	segment, _, _ := strings.Cut(strings.TrimSpace(version), ".")
	if strings.Trim(segment, "0123456789") != "" {
		return 0, false
	}
	major, err := strconv.Atoi(segment)
	return major, err == nil
}
