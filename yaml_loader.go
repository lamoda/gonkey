package gonkey

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lamoda/gonkey/v2/internal/jsonpath"
)

type yamlLoader struct {
	onCase        func(*Test, string, string, int)
	onPath        func(string, bool)
	testsLocation string
	fileFilter    string
}

func newYAMLLoader(testsLocation string) *yamlLoader {
	return &yamlLoader{
		testsLocation: testsLocation,
	}
}

func (l *yamlLoader) Load() ([]*Test, error) {
	path := l.testsLocation
	stat, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	return l.lookupPath(path, stat)
}

// lookupPath recursively walks over the directory and parses YML files it finds.
func (l *yamlLoader) lookupPath(path string, fi os.FileInfo) ([]*Test, error) {
	if fi.IsDir() && l.onPath != nil {
		l.onPath(path, true)
	}
	if !fi.IsDir() {
		if !l.fitsFilter(path) {
			return []*Test{}, nil
		}

		if l.onPath != nil {
			l.onPath(path, false)
		}

		return parseCases(path, l.onCase)
	}
	files, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	var tests []*Test
	for _, de := range files {
		if !de.IsDir() && !isYmlFile(de.Name()) {
			continue
		}

		fi, err = de.Info()
		if err != nil {
			return nil, err
		}

		moreTests, err := l.lookupPath(path+"/"+fi.Name(), fi)
		if err != nil {
			return nil, err
		}
		tests = append(tests, moreTests...)
	}

	return tests, nil
}

func (l *yamlLoader) fitsFilter(fileName string) bool {
	if l.fileFilter == "" {
		return true
	}

	return strings.Contains(fileName, l.fileFilter)
}

func isYmlFile(name string) bool {
	return strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml")
}

func loadJSONBody(testFile string, definition *jsonFileDefinition) (string, error) {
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
