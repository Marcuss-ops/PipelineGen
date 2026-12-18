package renderinggen

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// InventoryContractVersion is the version of the capability/inventory document
// this client emits and parses. Version 0 is the legacy shape: a bare JSON
// array of capability strings, exactly what the queue's GET /capabilities
// returned before the contract existed. A versioned document (version >= 1)
// is a JSON object that carries contract version, issuing revisions,
// freshness bounds, codecs and the copy-only mode next to the capability list
// (VeloxEditiingg #47, step 2).
const InventoryContractVersion = 1

// InventoryDocument is the versioned capability/inventory contract. Every
// field except Capabilities is optional so a Master that has not been
// upgraded yet can still serve a versioned envelope; the parser never
// invents values it did not receive.
type InventoryDocument struct {
	// ContractVersion is 0 for the legacy bare-array shape and
	// InventoryContractVersion (or higher) for the versioned object shape.
	ContractVersion int `json:"contract_version"`
	// MasterRevision names the Master build that assembled this document.
	MasterRevision string `json:"master_revision,omitempty"`
	// WorkerRevision names the worker build whose advertised features feed it.
	WorkerRevision string `json:"worker_revision,omitempty"`
	// IssuedAt is the RFC3339 instant the document was assembled.
	IssuedAt string `json:"issued_at,omitempty"`
	// TTLSeconds is how long the consumer may trust this document before it
	// must re-read the inventory.
	TTLSeconds int `json:"ttl_seconds,omitempty"`
	// Codecs lists the decode/encode codec profiles the inventory vouches for.
	Codecs []string `json:"codecs,omitempty"`
	// CopyOnly reports whether the advertised lane is the zero-decode/
	// zero-encode packet-copy path.
	CopyOnly bool `json:"copy_only,omitempty"`
	// Capabilities is the union of features live workers advertise.
	Capabilities []string `json:"capabilities"`
}

// ParseInventoryDocument decodes a capability inventory in either shape. The
// legacy bare array keeps ContractVersion 0; an object must carry a
// capabilities field (possibly empty) to be a document at all. Anything else
// is malformed and classified as a deterministic failure.
func ParseInventoryDocument(raw []byte) (InventoryDocument, error) {
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "[") {
		var capabilities []string
		if err := json.Unmarshal([]byte(trimmed), &capabilities); err != nil {
			return InventoryDocument{}, &InventoryError{Code: InventoryCodeMalformed, Cause: err}
		}
		if capabilities == nil {
			capabilities = []string{}
		}
		return InventoryDocument{ContractVersion: 0, Capabilities: capabilities}, nil
	}
	var doc InventoryDocument
	if err := json.Unmarshal([]byte(trimmed), &doc); err != nil {
		return InventoryDocument{}, &InventoryError{Code: InventoryCodeMalformed, Cause: err}
	}
	if doc.Capabilities == nil {
		return InventoryDocument{}, &InventoryError{
			Code:  InventoryCodeMalformed,
			Cause: fmt.Errorf("inventory document has no capabilities field"),
		}
	}
	if doc.ContractVersion == 0 {
		doc.ContractVersion = InventoryContractVersion
	}
	return doc, nil
}

// Expired reports whether the document carries freshness bounds that have
// already lapsed at the given instant. A document without bounds never
// expires here: freshness enforcement belongs to the issuer, and a consumer
// without a clock contract must not guess one.
func (d InventoryDocument) Expired(now time.Time) bool {
	if d.TTLSeconds <= 0 || strings.TrimSpace(d.IssuedAt) == "" {
		return false
	}
	issued, err := time.Parse(time.RFC3339, d.IssuedAt)
	if err != nil {
		return false
	}
	return now.After(issued.Add(time.Duration(d.TTLSeconds) * time.Second))
}

// InventoryErrorCode is the machine-readable classification of an inventory
// read failure. Consumers branch on this code — never on error prose — to
// decide whether a preflight failure is retryable or deterministic
// (VeloxEditiingg #47, step 2).
type InventoryErrorCode string

const (
	// InventoryCodeTimeout: the inventory read hit its deadline. Retryable.
	InventoryCodeTimeout InventoryErrorCode = "INVENTORY_TIMEOUT"
	// InventoryCodeUnreachable: transport-level failure (connection refused,
	// DNS, reset). Retryable.
	InventoryCodeUnreachable InventoryErrorCode = "INVENTORY_UNREACHABLE"
	// InventoryCodeHTTPRetryable: the endpoint answered 5xx or 429. Retryable.
	InventoryCodeHTTPRetryable InventoryErrorCode = "INVENTORY_HTTP_RETRYABLE"
	// InventoryCodeHTTPDeterministic: the endpoint answered 4xx. Deterministic.
	InventoryCodeHTTPDeterministic InventoryErrorCode = "INVENTORY_HTTP_DETERMINISTIC"
	// InventoryCodeMalformed: the endpoint answered 200 but the body is not a
	// parseable inventory. Deterministic.
	InventoryCodeMalformed InventoryErrorCode = "INVENTORY_MALFORMED"
)

// InventoryError carries the machine-readable classification of a failed
// inventory read. Its Error() string leads with the code so log lines and
// preflight failures stay greppable, while errors.As exposes Code, Retryable
// and the HTTP status to code paths that must branch mechanically.
type InventoryError struct {
	Code      InventoryErrorCode
	Retryable bool
	Status    int
	Cause     error
}

// Error implements error, leading with the machine-readable code.
func (e *InventoryError) Error() string {
	if e == nil {
		return "<nil>"
	}
	status := ""
	if e.Status != 0 {
		status = " HTTP " + strconv.Itoa(e.Status) + ":"
	}
	return fmt.Sprintf("%s (retryable=%v)%s %v", e.Code, e.Retryable, status, e.Cause)
}

// Unwrap exposes the cause to errors.Is and errors.As.
func (e *InventoryError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// ClassifyInventoryError returns err as a typed inventory classification. An
// error that already is an *InventoryError passes through unchanged; any other
// failure is classified from its cause chain (context deadline, net timeout,
// transport fault) so a consumer can branch on machine data even when the read
// came through the legacy Capabilities path.
func ClassifyInventoryError(err error) *InventoryError {
	if err == nil {
		return nil
	}
	var invErr *InventoryError
	if errors.As(err, &invErr) {
		return invErr
	}
	return classifyInventoryTransportError(err)
}

// InventoryErrRetryable reports whether err is an inventory read failure the
// caller may legitimately retry (timeout, unreachable endpoint, 5xx/429).
// Anything else — including a nil error — is not.
func InventoryErrRetryable(err error) bool {
	var invErr *InventoryError
	return errors.As(err, &invErr) && invErr.Retryable
}

// classifyInventoryTransportError maps a transport failure to its typed
// inventory classification. Timeouts (context deadline or net timeout) and
// every other transport fault (connection refused, DNS, reset) are retryable;
// the queue read is cheap and idempotent, so retrying is always safe.
func classifyInventoryTransportError(err error) *InventoryError {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		if errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			return &InventoryError{Code: InventoryCodeUnreachable, Retryable: true, Cause: err}
		}
		return &InventoryError{Code: InventoryCodeTimeout, Retryable: true, Cause: err}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &InventoryError{Code: InventoryCodeTimeout, Retryable: true, Cause: err}
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return &InventoryError{Code: InventoryCodeUnreachable, Retryable: true, Cause: err}
	}
	return &InventoryError{Code: InventoryCodeUnreachable, Retryable: true, Cause: err}
}

// classifyInventoryHTTPStatus maps a non-200 status to its typed
// classification: server-side and rate-limit faults are retryable, a 4xx is
// the endpoint saying no in a way a retry will not fix.
func classifyInventoryHTTPStatus(status int) *InventoryError {
	retryable := status >= 500 || status == http.StatusTooManyRequests
	code := InventoryCodeHTTPDeterministic
	if retryable {
		code = InventoryCodeHTTPRetryable
	}
	return &InventoryError{Code: code, Retryable: retryable, Status: status,
		Cause: fmt.Errorf("inventory endpoint answered HTTP %d", status)}
}

// inventoryReadTimeout bounds a single inventory read. The inventory is a
// tiny idempotent read a preflight depends on: a hung endpoint must fail fast
// into INVENTORY_TIMEOUT instead of stalling scene generation. Tests override
// it to keep failure-injection fast.
var inventoryReadTimeout = 15 * time.Second

// inventoryHTTPClient is the dedicated inventory read client. Unlike the
// streaming artifact clients, a fixed ceiling is correct here: the read must
// never outlive the preflight that gates on it.
var inventoryHTTPClient = &http.Client{Timeout: inventoryReadTimeout}

// Inventory reads the live capability inventory as a versioned document. It
// is the contract path of VeloxEditiingg #47 step 2: the caller receives a
// typed document (revisions, freshness, codecs, copy-only mode) and, on
// failure, an *InventoryError whose Code classifies the fault from machine
// data — never from string matching.
func (c *Client) Inventory(ctx context.Context) (InventoryDocument, error) {
	if c == nil {
		return InventoryDocument{}, &InventoryError{Code: InventoryCodeUnreachable, Cause: errors.New("inventory client is not configured")}
	}
	baseURL := strings.TrimRight(c.baseURL, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/capabilities", nil)
	if err != nil {
		return InventoryDocument{}, &InventoryError{Code: InventoryCodeMalformed, Cause: err}
	}
	resp, err := inventoryHTTPClient.Do(req)
	if err != nil {
		return InventoryDocument{}, classifyInventoryTransportError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		invErr := classifyInventoryHTTPStatus(resp.StatusCode)
		if len(strings.TrimSpace(string(raw))) > 0 {
			invErr.Cause = fmt.Errorf("inventory endpoint answered HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
		}
		return InventoryDocument{}, invErr
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return InventoryDocument{}, classifyInventoryTransportError(err)
	}
	doc, err := ParseInventoryDocument(raw)
	if err != nil {
		return InventoryDocument{}, err
	}
	return doc, nil
}
