// Package apiutil provides shared, leaf-only HTTP helpers for Gin handlers.
//
// pkg/apiutil is the canonical home for: BindJSON[T], the standard response helpers
// (OK / Error / BadRequest / InternalError / NotFound / Accepted), and ClampLimit.
// It is intentionally leaf-only (no imports from internal/) so any handler can
// consume it without dragging in transitive weight.
//
// Three redundant copies of these helpers used to live in internal/api/
// (internal/api/helpers.go and the now-deleted internal/api/sources/*/helpers.go
// duplicates). This package is the single source of truth.
package apiutil

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// BindJSONInto binds JSON into an existing pointer target. Returns false (and
// writes a 400 response) on error. Use BindJSON[T] in new code.

// BindJSON decodes JSON from the request body into a new value of type T.
// On error it writes a 400 response and returns false. This is the canonical
// idiom for type-safe request binding across all handlers:
//
//	req, ok := apiutil.BindJSON[FooRequest](c)
//	if !ok { return }
//
// All call sites previously using literal c.ShouldBindJSON should migrate to
// this helper so the 400 contract is uniform.
func BindJSON[T any](c *gin.Context) (T, bool) {
	var req T
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": err.Error()})
		return req, false
	}
	return req, true
}

// BindJSONStrict decodes like BindJSON but REJECTS unknown fields with a 400.
//
// This is the fix for the silent-no-op class: a payload field the server does
// not know ("copyright", before it existed; "write_summary", removed in
// 2026-12-10) used to be decoded and then never read, so the caller saw 200 and
// a job that quietly ignored the request (ticket
// rossella-izzo-clips-20261212/04).
//
// tolerated names fields that were removed on purpose: they are dropped and
// the decode succeeds, so historical payloads keep working. Anything else is
// an error naming the field.
func BindJSONStrict[T any](c *gin.Context, tolerated map[string]struct{}) (T, bool) {
	req, _, ok := BindJSONStrictDropped[T](c, tolerated)
	return req, ok
}

// BindJSONStrictDropped is BindJSONStrict plus the names of the tolerated
// fields that were actually dropped. A tolerated field is accepted for
// historical payloads, but accepting it silently is the same false-green
// shape the strict decode exists to remove: the caller must be able to log
// that the field was ignored.
func BindJSONStrictDropped[T any](c *gin.Context, tolerated map[string]struct{}) (T, []string, bool) {
	var req T
	var dropped []string
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 8<<20))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": err.Error()})
		return req, dropped, false
	}

	body := raw
	for attempts := 0; attempts < 16; attempts++ {
		decoder := json.NewDecoder(bytes.NewReader(body))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err == nil {
			return req, dropped, true
		} else if field, ok := unknownField(err); ok {
			if _, allowed := tolerated[field]; !allowed {
				c.JSON(http.StatusBadRequest, gin.H{
					"ok":    false,
					"error": fmt.Sprintf("unknown field %q: this server would ignore it, so the request is rejected", field),
				})
				return req, dropped, false
			}
			stripped, stripErr := dropTopLevelField(body, field)
			if stripErr != nil {
				c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": stripErr.Error()})
				return req, dropped, false
			}
			dropped = append(dropped, field)
			body = stripped
			continue
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": err.Error()})
			return req, dropped, false
		}
	}
	c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": "too many unknown fields tolerated"})
	return req, dropped, false
}

// unknownField extracts the field name from encoding/json's
// `json: unknown field "name"` error.
func unknownField(err error) (string, bool) {
	const marker = `unknown field "`
	msg := err.Error()
	i := strings.Index(msg, marker)
	if i < 0 {
		return "", false
	}
	rest := msg[i+len(marker):]
	if j := strings.IndexByte(rest, '"'); j > 0 {
		return rest[:j], true
	}
	return "", false
}

// dropTopLevelField re-encodes the body without one top-level key, keeping
// every other field's raw JSON untouched.
func dropTopLevelField(body []byte, field string) ([]byte, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, err
	}
	delete(obj, field)
	return json.Marshal(obj)
}

// ParseJSON decodes raw JSON bytes into a map. Returns nil on error.
// Convenience helper for "passthrough" payloads that have already been
// received as []byte (e.g. job results, async payloads).

// ClampLimit clamps a value to [def, max]; returns def if v <= 0 or v > max.
// Used by list/pagination endpoints to bound response sizes.
func ClampLimit(v, def, max int) int {
	if v <= 0 {
		return def
	}
	if v > max {
		return max
	}
	return v
}

// OK writes a 200 response with the given data payload.
func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, data)
}

// Accepted writes a 202 response (used by async job enqueue endpoints).
func Accepted(c *gin.Context, data any) {
	c.JSON(http.StatusAccepted, data)
}

// BadRequest writes a 400 response with the given message.
func BadRequest(c *gin.Context, msg string) {
	c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": msg})
}

// NotFound writes a 404 response with the given message.
func NotFound(c *gin.Context, msg string) {
	c.JSON(http.StatusNotFound, gin.H{"ok": false, "error": msg})
}

// InternalError writes a 500 response with err.Error() as the message.
func InternalError(c *gin.Context, err error) {
	c.JSON(http.StatusInternalServerError, gin.H{"ok": false, "error": err.Error()})
}

// Error writes a response with a custom HTTP status and message.
// Use this for status codes outside the standard 400/404/500 aliases
// (e.g. 503 Service Unavailable, 409 Conflict, 401 Unauthorized).
func Error(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"ok": false, "error": msg})
}
