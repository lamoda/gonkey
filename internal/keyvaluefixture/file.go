package keyvaluefixture

import (
	"errors"
	"fmt"
	"path/filepath"
)

var (
	ErrFixtureNotFound  = errors.New("fixture not found")
	ErrFixtureFileLoad  = errors.New("failed to load fixture file")
	ErrFixtureParseFile = errors.New("failed to parse fixture file")
)

func loadError(fixtureName string, err error) error {
	return fmt.Errorf("%w %s: %w", ErrFixtureFileLoad, fixtureName, err)
}

func parseError(fixtureName string, err error) error {
	return fmt.Errorf("%w %s: %w", ErrFixtureParseFile, fixtureName, err)
}

type FileParser struct {
	locations []string
}

func New(locations []string) *FileParser {
	return &FileParser{
		locations: locations,
	}
}

func (l *FileParser) ParseFiles(ctx *Context, names []string) ([]*Fixture, error) {
	fileNameCache := make(map[string]struct{})
	var fixtures []*Fixture

	for _, name := range names {
		for _, loc := range l.locations {
			filename, err := l.getFirstExistsFileName(name, loc)
			if err != nil {
				return nil, loadError(name, err)
			}
			if _, ok := fileNameCache[filename]; ok {
				continue
			}

			fixture, err := l.parseYAML(ctx, filename)
			if err != nil {
				return nil, parseError(filename, err)
			}

			fixtures = append(fixtures, fixture)
			fileNameCache[filename] = struct{}{}
		}
	}

	return fixtures, nil
}

func (l *FileParser) getFirstExistsFileName(name, location string) (string, error) {
	candidates := []string{
		name,
		name + ".yaml",
		name + ".yml",
	}

	for _, p := range candidates {
		path := filepath.Join(location, p)
		paths, err := filepath.Glob(path)
		if err != nil {
			return "", err
		}
		if len(paths) > 0 {
			return paths[0], nil
		}
	}

	return "", ErrFixtureNotFound
}
