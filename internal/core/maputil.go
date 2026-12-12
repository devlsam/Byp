package core

import (
	"encoding/base64"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

func deepCloneMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = deepCloneValue(v)
	}
	return dst
}

func deepCloneValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		return deepCloneMap(val)
	case []map[string]any:
		out := make([]map[string]any, len(val))
		for i, item := range val {
			out[i] = deepCloneMap(item)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = deepCloneValue(item)
		}
		return out
	case []string:
		return slices.Clone(val)
	case []int:
		return slices.Clone(val)
	default:
		return v
	}
}

func asMapSlice(v any) ([]map[string]any, bool) {
	switch s := v.(type) {
	case []map[string]any:
		return s, true
	case []any:
		out := make([]map[string]any, 0, len(s))
		for _, item := range s {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out, len(out) > 0
	default:
		return nil, false
	}
}

func asStringSlice(v any) []string {
	switch s := v.(type) {
	case []string:
		return s
	case []any:
		out := make([]string, 0, len(s))
		for _, item := range s {
			if str, ok := item.(string); ok && str != "" {
				out = append(out, str)
			}
		}
		return out
	default:
		return nil
	}
}

func asIntSlice(v any) []int {
	switch s := v.(type) {
	case []int:
		return slices.Clone(s)
	case []any:
		out := make([]int, 0, len(s))
		for _, item := range s {
			out = append(out, extractJSONInt(item))
		}
		return out
	default:
		return nil
	}
}

func extractJSONInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	case string:
		p, err := strconv.Atoi(strings.TrimSpace(n))
		if err != nil {
			return 0
		}
		return p
	default:
		return 0
	}
}

func ensureNestedMap(root map[string]any, keys ...string) map[string]any {
	cur := root
	for _, k := range keys {
		next, ok := cur[k].(map[string]any)
		if !ok || next == nil {
			next = make(map[string]any)
			cur[k] = next
		}
		cur = next
	}
	return cur
}

func splitCleanCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func parseReservedBytes(csv string) []int {
	trimmed := strings.TrimSpace(csv)
	if trimmed == "" {
		return nil
	}
	var res []int
	for _, part := range strings.Split(trimmed, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && n >= 0 && n <= 255 {
			res = append(res, n)
		}
	}
	return res
}

// decodeBase64Safe safely decodes standard, URL-safe, or unpadded base64 strings.
func decodeBase64Safe(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "-", "+")
	s = strings.ReplaceAll(s, "_", "/")
	switch len(s) % 4 {
	case 2:
		s += "=="
	case 3:
		s += "="
	}
	return base64.StdEncoding.DecodeString(s)
}

func decodePercentRemark(s string) string {
	cur := strings.TrimSpace(s)
	for range 2 {
		if !strings.Contains(cur, "%") {
			break
		}
		dec, err := url.PathUnescape(cur)
		if err != nil || dec == "" || dec == cur {
			break
		}
		cur = dec
	}
	return cur
}

func stripSchemePrefix(line, scheme string) (string, bool) {
	if len(line) < len(scheme) || !strings.EqualFold(line[:len(scheme)], scheme) {
		return "", false
	}
	return line[len(scheme):], true
}

