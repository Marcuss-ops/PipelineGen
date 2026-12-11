package asset

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// MetadataString extracts a string-typed value from a metadata map.
// Returns "" when the map is nil, the key is absent, or the value is not a string.
// Trims whitespace from the result.
func MetadataString(meta map[string]any, key string) string {
	if meta == nil {
		return ""
	}
	raw, ok := meta[key]
	if !ok || raw == nil {
		return ""
	}
	if s, ok := raw.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

// MetadataBool extracts a bool-typed value from a metadata map.
// Accepts both bool and string ("true"/"false", case-insensitive).
// Returns false when the map is nil, the key is absent, or the value
// cannot be interpreted as a boolean.
func MetadataBool(meta map[string]any, key string) bool {
	if meta == nil {
		return false
	}
	raw, ok := meta[key]
	if !ok || raw == nil {
		return false
	}
	if v, ok := raw.(bool); ok {
		return v
	}
	if s, ok := raw.(string); ok {
		return strings.EqualFold(strings.TrimSpace(s), "true")
	}
	return false
}

// MetadataFloat extracts a float64-typed value from a metadata map.
// Accepts float64, float32, int, int64, and string (via strconv.ParseFloat).
// Also handles json.Number (fmt.Stringer) via the string path.
// Returns 0 when the map is nil, the key is absent, or the value
// cannot be interpreted as a float.
func MetadataFloat(meta map[string]any, key string) float64 {
	if meta == nil {
		return 0
	}
	raw, ok := meta[key]
	if !ok || raw == nil {
		return 0
	}
	switch v := raw.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case json.Number:
		if f, err := v.Float64(); err == nil {
			return f
		}
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f
	}
	return 0
}

// MetadataStringSlice extracts a []string-typed value from a metadata map.
// Accepts []string (direct), []any (each element cast to string), and string
// (JSON-encoded array, e.g. `["a","b"]`).
// Returns nil when the map is nil, the key is absent, or the value
// cannot be interpreted as a string slice.
func MetadataStringSlice(meta map[string]any, key string) []string {
	if meta == nil {
		return nil
	}
	raw, ok := meta[key]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		if strings.TrimSpace(v) == "" {
			return nil
		}
		var out []string
		if err := json.Unmarshal([]byte(v), &out); err == nil {
			return out
		}
	}
	return nil
}

// MetadataInt extracts an int-typed value from a metadata map.
// Accepts int, int32, int64, float64 (truncated), json.Number, and string
// (via strconv.Atoi). Returns 0 when the map is nil, the key is absent,
// or the value cannot be interpreted as an integer.
//
// This is the ONE integer parser for metadata. Asset.GetMetadataInt delegates
// here so a value written as int32 or as a decimal string is read the same way
// by every caller (ticket asset-semantic-hardening/01).
func MetadataInt(meta map[string]any, key string) int {
	if meta == nil {
		return 0
	}
	raw, ok := meta[key]
	if !ok || raw == nil {
		return 0
	}
	switch v := raw.(type) {
	case int:
		return v
	case int8:
		return int(v)
	case int16:
		return int(v)
	case int32:
		return int(v)
	case int64:
		return int(v)
	case uint:
		return int(v)
	case uint8:
		return int(v)
	case uint16:
		return int(v)
	case uint32:
		return int(v)
	case uint64:
		if v > math.MaxInt {
			return 0
		}
		return int(v)
	case float64:
		return int(v)
	case float32:
		return int(v)
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return int(i)
		}
	case string:
		if i, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return i
		}
	}
	return 0
}

// MetadataInt64 extracts an exact int64 from a metadata map.
//
// It is the strict reader for file sizes and other physical facts (ticket
// asset-semantic-hardening/01): a fractional, NaN/Inf, malformed or
// overflowing value is rejected instead of being silently truncated. Integer
// Go types, integral float64/json.Number values and base-10 integer strings
// are accepted; "763877" and 763877 therefore have the same meaning. A
// negative value is returned as-is so the caller can apply its own policy;
// Asset.SizeBytes treats it as unknown.
func MetadataInt64(meta map[string]any, key string) (int64, bool) {
	if meta == nil {
		return 0, false
	}
	raw, ok := meta[key]
	if !ok || raw == nil {
		return 0, false
	}
	switch v := raw.(type) {
	case int:
		return int64(v), true
	case int8:
		return int64(v), true
	case int16:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case uint:
		if uint64(v) > math.MaxInt64 {
			return 0, false
		}
		return int64(v), true
	case uint8:
		return int64(v), true
	case uint16:
		return int64(v), true
	case uint32:
		return int64(v), true
	case uint64:
		if v > math.MaxInt64 {
			return 0, false
		}
		return int64(v), true
	case float64:
		return integralFloatToInt64(v)
	case float32:
		return integralFloatToInt64(float64(v))
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return i, true
		}
		f, err := v.Float64()
		if err != nil {
			return 0, false
		}
		return integralFloatToInt64(f)
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return 0, false
		}
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return i, true
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, false
		}
		return integralFloatToInt64(f)
	}
	return 0, false
}

func integralFloatToInt64(value float64) (int64, bool) {
	if math.IsNaN(value) || math.IsInf(value, 0) || value != math.Trunc(value) {
		return 0, false
	}
	if value < math.MinInt64 || value > math.MaxInt64 {
		return 0, false
	}
	return int64(value), true
}

// MetadataStringSliceText joins a metadata string slice into a single
// space-separated string. Convenience wrapper around MetadataStringSlice.
func MetadataStringSliceText(meta map[string]any, key string) string {
	values := MetadataStringSlice(meta, key)
	return strings.Join(values, " ")
}
