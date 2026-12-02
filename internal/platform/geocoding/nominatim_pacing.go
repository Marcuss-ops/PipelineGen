package geocoding

import (
	"context"
	"strings"
	"time"

	capgeocoding "github.com/Marcuss-ops/PipelineGen/internal/capabilities/geocoding"
)

// providerIdentity records which adapter and endpoint produced a cached hit,
// so a cache entry can always be traced back to its provider.
func (n *Nominatim) providerIdentity() string {
	return "nominatim(" + n.baseURL + ")"
}

func classifyScope(query, category, typ, addressType string, address map[string]string) string {
	query = strings.ToLower(strings.TrimSpace(query))
	category = strings.ToLower(category)
	typ = strings.ToLower(typ)
	addressType = strings.ToLower(addressType)
	if typ == "continent" || strings.EqualFold(address["continent"], query) {
		return "continent"
	}
	if typ == "country" || addressType == "country" || strings.EqualFold(address["country"], query) {
		return "country"
	}
	if typ == "state" || typ == "region" || typ == "province" || addressType == "state" || addressType == "region" || strings.EqualFold(address["state"], query) || strings.EqualFold(address["region"], query) || strings.EqualFold(address["province"], query) {
		return "region"
	}
	if typ == "city" || typ == "town" || typ == "village" || typ == "municipality" || typ == "administrative" || addressType == "city" || addressType == "town" || addressType == "village" {
		return "city"
	}
	if category == "place" {
		return "city"
	}
	return ""
}

// waitForPermit serializes public-service requests from this adapter and
// spaces them by the configured interval. The lock stays held while waiting
// and until lastRequest is updated so concurrent callers cannot burst.
func (n *Nominatim) waitForPermit(ctx context.Context) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.lastRequest.IsZero() {
		n.lastRequest = time.Now()
		return nil
	}
	remaining := n.minimumInterval - time.Since(n.lastRequest)
	if remaining > 0 {
		timer := time.NewTimer(remaining)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	n.lastRequest = time.Now()
	return nil
}

// nominatimFeatureType maps a canonical cartographic level to Nominatim's
// featureType vocabulary. A continent has no featureType of its own, so an
// empty return means "send no hint"; the scope gate above still applies.
func nominatimFeatureType(level string) string {
	switch level {
	case capgeocoding.LevelCountry:
		return "country"
	case capgeocoding.LevelRegion:
		return "state"
	case capgeocoding.LevelMunicipality:
		return "city"
	default:
		return ""
	}
}
