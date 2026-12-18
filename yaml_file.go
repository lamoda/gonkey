package gonkey

import (
	"os"
	"strings"
)

type yamlLoader struct {
	testsLocation string
	fileFilter    string
}

func newYAMLLoader(testsLocation string) *yamlLoader {
	return &yamlLoader{
		testsLocation: testsLocation,
	}
}

func (l *yamlLoader) Load() ([]*Test, error) {
	return l.parseTestsWithCases(l.testsLocation)
}

func (l *yamlLoader) SetFileFilter(f string) {
	l.fileFilter = f
}

func (l *yamlLoader) parseTestsWithCases(path string) ([]*Test, error) {
	stat, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	return l.lookupPath(path, stat)
}

// lookupPath recursively walks over the directory and parses YML files it finds.
func (l *yamlLoader) lookupPath(path string, fi os.FileInfo) ([]*Test, error) {
	if !fi.IsDir() {
		if !l.fitsFilter(path) {
			return []*Test{}, nil
		}

		return parseTestDefinitionFile(path)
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
