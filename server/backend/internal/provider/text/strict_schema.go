package text

import (
	"encoding/json"
	"sort"
)

// toOpenAIStrictSchema normalizes a JSON Schema so it satisfies OpenAI strict mode:
// every object has additionalProperties:false and all properties listed in required,
// with originally-optional fields wrapped as nullable.
func toOpenAIStrictSchema(raw json.RawMessage) (any, error) {
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	return normalizeStrictNode(root), nil
}

func normalizeStrictNode(node map[string]any) map[string]any {
	out := cloneMap(node)
	if items, ok := out["items"].(map[string]any); ok {
		out["items"] = normalizeStrictNode(items)
	}
	if anyOf, ok := out["anyOf"].([]any); ok {
		out["anyOf"] = normalizeSchemaSlice(anyOf)
	}
	props, hasProps := out["properties"].(map[string]any)
	if hasProps {
		out["additionalProperties"] = false
		reqSet := toStringSet(out["required"])
		keys := sortedKeys(props)
		newProps := make(map[string]any, len(keys))
		for _, k := range keys {
			child, ok := props[k].(map[string]any)
			if !ok {
				newProps[k] = props[k]
				continue
			}
			norm := normalizeStrictNode(child)
			if !reqSet[k] {
				norm = makeNullableNode(norm)
			}
			newProps[k] = norm
		}
		out["properties"] = newProps
		out["required"] = keys
	} else if out["type"] == "object" {
		out["additionalProperties"] = false
	}
	return out
}

func normalizeSchemaSlice(items []any) []any {
	out := make([]any, len(items))
	for i, v := range items {
		if m, ok := v.(map[string]any); ok {
			out[i] = normalizeStrictNode(m)
		} else {
			out[i] = v
		}
	}
	return out
}

func makeNullableNode(node map[string]any) map[string]any {
	if _, hasAnyOf := node["anyOf"]; hasAnyOf {
		return node
	}
	if node["type"] == "object" {
		return map[string]any{"anyOf": []any{node, map[string]any{"type": "null"}}}
	}
	out := cloneMap(node)
	switch t := out["type"].(type) {
	case string:
		if t != "null" {
			out["type"] = []string{t, "null"}
		}
	case []any:
		if !containsNullType(t) {
			out["type"] = append(append([]any(nil), t...), "null")
		}
	}
	return out
}

func containsNullType(arr []any) bool {
	for _, v := range arr {
		if s, _ := v.(string); s == "null" {
			return true
		}
	}
	return false
}

func toStringSet(v any) map[string]bool {
	set := make(map[string]bool)
	arr, ok := v.([]any)
	if !ok {
		return set
	}
	for _, item := range arr {
		if s, ok := item.(string); ok {
			set[s] = true
		}
	}
	return set
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func cloneMap(src map[string]any) map[string]any {
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
