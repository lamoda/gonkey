package yaml_file

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/lamoda/gonkey/v2/internal/jsonpath"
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
	result, err := jsonpath.ApplyOverrides(data, definition.OverrideParams)
	if err != nil {
		return "", fmt.Errorf("%s: %w", file, err)
	}

	return string(result), nil
}
