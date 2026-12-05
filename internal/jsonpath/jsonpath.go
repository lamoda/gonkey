// Package jsonpath reads values using dotted object keys and numeric array indexes.
package jsonpath

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// Result is a value found at a JSON path.
type Result struct {
	raw    json.RawMessage
	exists bool
}

// Exists reports whether the path matched a value. A JSON null value exists.
func (r Result) Exists() bool {
	return r.exists
}

// String returns a GJSON-compatible string representation of the value.
func (r Result) String() string {
	if !r.exists {
		return ""
	}

	raw := bytes.TrimSpace(r.raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return ""
	}

	switch raw[0] {
	case '"':
		var value string
		if json.Unmarshal(raw, &value) == nil {
			return value
		}
	case '{', '[':
		return string(raw)
	}

	value := string(raw)
	if strings.ContainsAny(value, ".eE") {
		if number, err := strconv.ParseFloat(value, 64); err == nil {
			return strconv.FormatFloat(number, 'f', -1, 64)
		}
	}

	return value
}

// Get returns the JSON value at path. Paths use dot-separated object keys and
// numeric array indexes, for example "author.id" or "results.0.name".
func Get(data []byte, path string) Result {
	results := GetMany(data, path)

	return results[0]
}

// GetMany resolves each path against data. Invalid JSON produces non-existent
// results, matching the behavior of a lookup that does not find a path.
func GetMany(data []byte, paths ...string) []Result {
	results := make([]Result, len(paths))
	var root json.RawMessage
	if json.Unmarshal(data, &root) != nil {
		return results
	}

	for i, path := range paths {
		results[i] = get(root, path)
	}

	return results
}

func get(root json.RawMessage, path string) Result {
	current := root
	if path == "" {
		return Result{raw: current, exists: true}
	}

	for part := range strings.SplitSeq(path, ".") {
		current = bytes.TrimSpace(current)
		if len(current) == 0 {
			return Result{}
		}

		switch current[0] {
		case '{':
			var object map[string]json.RawMessage
			if json.Unmarshal(current, &object) != nil {
				return Result{}
			}

			value, ok := object[part]
			if !ok {
				return Result{}
			}

			current = value
		case '[':
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 {
				return Result{}
			}

			var array []json.RawMessage
			if json.Unmarshal(current, &array) != nil || index >= len(array) {
				return Result{}
			}

			current = array[index]
		default:
			return Result{}
		}
	}

	return Result{raw: current, exists: true}
}
