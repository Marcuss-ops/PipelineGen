package asset

import "errors"

// Certification errors are typed because they must never be retried as a
// transient provider/outbox failure. A certification either belongs to the
// exact bytes named by its SHA256, or it is invalid.
var (
	// ErrCertificationConflict means two receipts for the SAME asset and the
	// SAME SHA disagree on profile, policy or output digest. The caller must
	// fail closed instead of choosing one.
	ErrCertificationConflict = errors.New("asset: conflicting certification for identical content")

	// ErrCertificationWithoutReceipt means a policy that requires physical
	// proof was invoked without an executor receipt.
	ErrCertificationWithoutReceipt = errors.New("asset: required certification receipt is missing")

	// ErrCertificationStale means a receipt produced for different bytes was
	// offered for the current asset identity.
	ErrCertificationStale = errors.New("asset: certification belongs to different content")

	// ErrCertificationReceiptShape means metadata.copyright_receipt was
	// serialised as a JSON string instead of a structured object.
	ErrCertificationReceiptShape = errors.New("asset: certification receipt is not a structured object")
)
