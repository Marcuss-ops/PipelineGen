package delivery

import (
	"context"
	"errors"
)

// LocationResolverPort resolves the Drive folder id for a semantic location
// and destination. Pure port owned by the kernel so infra adapters
// (platform/drive/resolver) do not have to import capabilities.
type LocationResolverPort interface {
	Resolve(ctx context.Context, loc AssetLocationInput, dest DestinationKey) (string, error)
}

var (
	// ErrLocationResolverEmpty surfaces when the resolver is asked to
	// resolve a zero-value AssetLocationInput.
	ErrLocationResolverEmpty = errors.New(
		"sourcing: LocationResolver.Resolve called with empty AssetLocationInput",
	)

	// ErrLocationResolverDestinationUnsupported surfaces when the
	// resolver is asked to resolve a (Location, DestinationKey) pair
	// for which the canonical per-destination mapping table does not
	// define a segment shape.
	ErrLocationResolverDestinationUnsupported = errors.New(
		"sourcing: LocationResolver.Resolve: destination does not support semantic-location mapping",
	)

	// ErrLocationResolverIncompatibleFields surfaces when the input
	// carries a field that is mutually-exclusive with the destination.
	ErrLocationResolverIncompatibleFields = errors.New(
		"sourcing: LocationResolver.Resolve: location carries fields incompatible with destination",
	)
)
