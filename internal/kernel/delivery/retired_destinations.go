package delivery

// ErrDestinationParentMismatch is returned when a live Drive upload lands in
// a parent different from the resolved destination.
var ErrDestinationParentMismatch = errDestinationParentMismatch

// retiredDestinationAliases maps every retired destination key to the
// canonical successor.
var retiredDestinationAliases = map[DestinationKey]DestinationKey{
	"artlist": DestinationStock,
}

// CanonicalizeDestination folds a retired destination key into its canonical
// successor and returns every other key unchanged.
func CanonicalizeDestination(key DestinationKey) DestinationKey {
	if canonical, ok := retiredDestinationAliases[key]; ok {
		return canonical
	}
	return key
}
