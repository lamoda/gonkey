package jsonpath

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// ApplyOverrides sets JSON values at dotted object paths with bracketed array
// indexes. It applies paths in lexicographic order and preserves JSON numbers.
func ApplyOverrides(data []byte, overrides map[string]any) ([]byte, error) {
	var body any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&body); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}
	if len(bytes.Trim(data[decoder.InputOffset():], " \t\r\n")) != 0 {
		return nil, errors.New("failed to parse JSON: unexpected data after JSON value")
	}
	for _, path := range slices.Sorted(maps.Keys(overrides)) {
		parts, err := parseJSONPath(path)
		if err == nil {
			body, err = setJSONValue(body, parts, overrides[path])
		}
		if err != nil {
			return nil, fmt.Errorf("invalid overrideParams path %q: %w", path, err)
		}
	}

	result, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to encode JSON: %w", err)
	}

	return result, nil
}

type jsonPathPart struct {
	key   string
	index int
	isIdx bool
}

func parseJSONPath(path string) ([]jsonPathPart, error) {
	var parts []jsonPathPart
	for i := 0; i < len(path); {
		switch path[i] {
		case '.':
			i++
		case '[':
			end := strings.IndexByte(path[i+1:], ']')
			if end < 0 {
				return nil, errors.New("missing closing ]")
			}
			end += i + 1
			idx, err := strconv.Atoi(path[i+1 : end])
			if err != nil || idx < 0 {
				return nil, errors.New("array index must be a non-negative integer")
			}
			parts = append(parts, jsonPathPart{index: idx, isIdx: true})
			i = end + 1
		default:
			start := i
			for i < len(path) && path[i] != '.' && path[i] != '[' {
				i++
			}
			if start == i {
				return nil, errors.New("empty path component")
			}
			parts = append(parts, jsonPathPart{key: path[start:i]})
		}
	}
	if len(parts) == 0 {
		return nil, errors.New("path must not be empty")
	}

	return parts, nil
}

// Copy the containers on the path so overrides supplied by the caller can be
// reused even when a later path updates a value inserted by an earlier path.
func setJSONValue(current any, parts []jsonPathPart, value any) (any, error) {
	if len(parts) == 0 {
		return value, nil
	}

	part := parts[0]
	if part.isIdx {
		array, ok := current.([]any)
		if !ok || part.index >= len(array) {
			return nil, fmt.Errorf("index %d does not exist in an array", part.index)
		}
		child, err := setJSONValue(array[part.index], parts[1:], value)
		if err != nil {
			return nil, err
		}
		array = slices.Clone(array)
		array[part.index] = child

		return array, nil
	}

	object, ok := current.(map[string]any)
	if !ok || object == nil {
		return nil, fmt.Errorf("component %q requires a JSON object", part.key)
	}
	child, exists := object[part.key]
	if !exists && len(parts) > 1 {
		if parts[1].isIdx {
			return nil, fmt.Errorf("cannot create missing array %q", part.key)
		}
		child = map[string]any{}
	}
	child, err := setJSONValue(child, parts[1:], value)
	if err != nil {
		return nil, err
	}
	object = maps.Clone(object)
	object[part.key] = child

	return object, nil
}
