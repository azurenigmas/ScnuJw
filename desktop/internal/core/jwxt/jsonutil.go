package jwxt

import (
	"encoding/json"
	"strconv"
	"strings"
)

type jsonObj = map[string]any

func parseJSONAny(body string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

func asObj(v any) jsonObj {
	m, _ := v.(map[string]any)
	return m
}

func asArr(v any) []any {
	a, _ := v.([]any)
	return a
}

func extractArray(root any) []any {
	switch v := root.(type) {
	case []any:
		return v
	case map[string]any:
		for _, k := range []string{"items", "rows", "data"} {
			if a := asArr(v[k]); a != nil {
				return a
			}
		}
	}
	return nil
}

func jText(m jsonObj, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, k := range keys {
		raw, ok := m[k]
		if !ok || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case string:
			if strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		case json.Number:
			if v.String() != "" {
				return v.String()
			}
		case bool:
			if v {
				return "true"
			}
			return "false"
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		}
	}
	return ""
}

func jInt(m jsonObj, keys ...string) int {
	s := jText(m, keys...)
	if s == "" {
		return 0
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int(f)
	}
	return 0
}

func jDouble(m jsonObj, keys ...string) (float64, bool) {
	s := jText(m, keys...)
	if s == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

func jArray(m jsonObj, keys ...string) []any {
	if m == nil {
		return nil
	}
	for _, k := range keys {
		if a := asArr(m[k]); a != nil {
			return a
		}
	}
	return nil
}

func jChild(m jsonObj, keys ...string) jsonObj {
	if m == nil {
		return nil
	}
	for _, k := range keys {
		if c := asObj(m[k]); c != nil {
			return c
		}
	}
	return nil
}
