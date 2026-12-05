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
	if projection, ok := parseObjectProjection(path); ok {
		return project(root, projection)
	}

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

type projectionField struct {
	name string
	path string
}

// parseObjectProjection recognizes GJSON's object projection form, such as
// {name:author.name,active:author.active}. Fields without matching source
// values are omitted from the resulting object.
func parseObjectProjection(path string) ([]projectionField, bool) {
	path = strings.TrimSpace(path)
	if len(path) < 2 || path[0] != '{' || path[len(path)-1] != '}' {
		return nil, false
	}

	parts, ok := splitProjectionFields(path[1 : len(path)-1])
	if !ok {
		return nil, false
	}

	fields := make([]projectionField, 0, len(parts))
	for _, part := range parts {
		separator := projectionSeparator(part, ':')
		if separator < 0 {
			return nil, false
		}

		name, ok := projectionName(strings.TrimSpace(part[:separator]))
		fieldPath := strings.TrimSpace(part[separator+1:])
		if !ok || fieldPath == "" {
			return nil, false
		}
		fields = append(fields, projectionField{name: name, path: fieldPath})
	}

	return fields, true
}

func splitProjectionFields(expression string) ([]string, bool) {
	if strings.TrimSpace(expression) == "" {
		return nil, false
	}

	var parts []string
	start := 0
	var quote byte
	escaped := false
	curlyDepth, squareDepth, parenDepth := 0, 0, 0

	for i := 0; i < len(expression); i++ {
		char := expression[i]
		if quote != 0 {
			if escaped {
				escaped = false

				continue
			}
			if char == '\\' {
				escaped = true

				continue
			}
			if char == quote {
				quote = 0
			}

			continue
		}

		switch char {
		case '"', '\'':
			quote = char
		case '{':
			curlyDepth++
		case '}':
			curlyDepth--
		case '[':
			squareDepth++
		case ']':
			squareDepth--
		case '(':
			parenDepth++
		case ')':
			parenDepth--
		case ',':
			if curlyDepth == 0 && squareDepth == 0 && parenDepth == 0 {
				part := strings.TrimSpace(expression[start:i])
				if part == "" {
					return nil, false
				}
				parts = append(parts, part)
				start = i + 1
			}
		}

		if curlyDepth < 0 || squareDepth < 0 || parenDepth < 0 {
			return nil, false
		}
	}

	if quote != 0 || curlyDepth != 0 || squareDepth != 0 || parenDepth != 0 {
		return nil, false
	}
	part := strings.TrimSpace(expression[start:])
	if part == "" {
		return nil, false
	}

	return append(parts, part), true
}

func projectionSeparator(expression string, separator byte) int {
	var quote byte
	escaped := false
	curlyDepth, squareDepth, parenDepth := 0, 0, 0

	for i := 0; i < len(expression); i++ {
		char := expression[i]
		if quote != 0 {
			if escaped {
				escaped = false

				continue
			}
			if char == '\\' {
				escaped = true

				continue
			}
			if char == quote {
				quote = 0
			}

			continue
		}

		if char == separator && curlyDepth == 0 && squareDepth == 0 && parenDepth == 0 {
			return i
		}

		switch char {
		case '"', '\'':
			quote = char
		case '{':
			curlyDepth++
		case '}':
			curlyDepth--
		case '[':
			squareDepth++
		case ']':
			squareDepth--
		case '(':
			parenDepth++
		case ')':
			parenDepth--
		}
	}

	return -1
}

func projectionName(name string) (string, bool) {
	if name == "" {
		return "", false
	}
	if name[0] != '"' {
		return name, true
	}

	var decoded string
	if err := json.Unmarshal([]byte(name), &decoded); err != nil || decoded == "" {
		return "", false
	}

	return decoded, true
}

func project(root json.RawMessage, fields []projectionField) Result {
	var projected bytes.Buffer
	projected.WriteByte('{')
	first := true
	for _, field := range fields {
		value := get(root, field.path)
		if !value.exists {
			continue
		}

		if !first {
			projected.WriteByte(',')
		}
		first = false
		name, _ := json.Marshal(field.name)
		projected.Write(name)
		projected.WriteByte(':')
		projected.Write(bytes.TrimSpace(value.raw))
	}
	projected.WriteByte('}')

	return Result{raw: projected.Bytes(), exists: true}
}
