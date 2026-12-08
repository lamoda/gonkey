package yaml_file

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func loadJSONBody(testFile string, definition *JSONFileDefinition) (string, error) {
	if definition.File == "" {
		return "", errors.New("file must be specified")
	}
	file := definition.File
	if !filepath.IsAbs(file) {
		file = filepath.Join(filepath.Dir(testFile), file)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", file, err)
	}
	var body any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&body); err != nil {
		return "", fmt.Errorf("failed to parse JSON in %s: %w", file, err)
	}
	for path, value := range definition.OverrideParams {
		if err := setJSONPath(&body, path, value); err != nil {
			return "", fmt.Errorf("invalid overrideParams path %q: %w", path, err)
		}
	}
	result, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("failed to encode JSON from %s: %w", file, err)
	}

	return string(result), nil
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

func setJSONPath(root *any, path string, value any) error {
	parts, err := parseJSONPath(path)
	if err != nil {
		return err
	}

	return setJSONValue(root, parts, value)
}

func setJSONValue(current *any, parts []jsonPathPart, value any) error {
	part := parts[0]
	if part.isIdx {
		array, ok := (*current).([]any)
		if !ok || part.index >= len(array) {
			return fmt.Errorf("index %d does not exist in an array", part.index)
		}
		if len(parts) == 1 {
			array[part.index] = value

			return nil
		}

		return setJSONValue(&array[part.index], parts[1:], value)
	}
	object, ok := (*current).(map[string]any)
	if !ok {
		return fmt.Errorf("component %q requires a JSON object", part.key)
	}
	child, exists := object[part.key]
	if !exists {
		if len(parts) == 1 {
			object[part.key] = value

			return nil
		}
		if parts[1].isIdx {
			return fmt.Errorf("cannot create missing array %q", part.key)
		}
		child = map[string]any{}
	}
	if len(parts) == 1 {
		object[part.key] = value

		return nil
	}
	if err := setJSONValue(&child, parts[1:], value); err != nil {
		return err
	}
	object[part.key] = child

	return nil
}
