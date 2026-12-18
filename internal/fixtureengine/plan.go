package fixtureengine

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/lamoda/gonkey/v2/internal/yamlcompat"
	"github.com/lamoda/gonkey/v2/variables"
)

type Row map[string]any

type Eval string
type rowsDict map[string]Row

type fixture struct {
	Inherits          []string
	Tables, Templates yamlcompat.MapSlice
	Exports           yamlcompat.MapSlice
}
type batch struct {
	name string
	rows []Row
}
type file struct {
	path    string
	tables  []batch
	exports yamlcompat.MapSlice
}

// Plan gathers all tables before storage reset, then executes files in dependency order.
type Plan struct {
	location                     string
	files                        []file
	Tables                       []string
	seen, visiting               map[string]bool
	refsDefinition, refsInserted rowsDict
	vars                         *variables.Variables
}

func Prepare(location string, names []string, vars *variables.Variables) (*Plan, error) {
	local := variables.New()
	local.Merge(vars)
	local.Functions = vars.Functions
	p := &Plan{
		location:       location,
		seen:           map[string]bool{},
		visiting:       map[string]bool{},
		refsDefinition: rowsDict{},
		refsInserted:   rowsDict{},
		vars:           local,
	}
	for _, name := range names {
		if err := p.loadFile(name); err != nil {
			return nil, fmt.Errorf("fixture %s: %w", name, err)
		}
	}

	return p, nil
}

func (f *Plan) loadFile(name string) error {
	candidates := []string{
		f.location + "/" + name,
		f.location + "/" + name + ".yml",
		f.location + "/" + name + ".yaml",
	}
	var err error
	var file string
	for _, candidate := range candidates {
		if _, err = os.Stat(candidate); err == nil {
			file = candidate

			break
		}
	}
	if err != nil {
		return err
	}

	file = filepath.Clean(file)
	if f.visiting[file] {
		return fmt.Errorf("cyclic inheritance at %s", file)
	}
	if f.seen[file] {
		return nil
	}
	f.visiting[file] = true
	defer delete(f.visiting, file)
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if err = f.loadYml(file, data); err != nil {
		return fmt.Errorf("fixture %s: %w", file, err)
	}
	f.seen[file] = true

	return nil
}

func (f *Plan) loadYml(path string, data []byte) error {
	doc := file{path: path}
	// read yml into struct
	var loadedFixture fixture
	if err := yamlcompat.Unmarshal(data, &loadedFixture); err != nil {
		return err
	}

	// load inherits
	for _, inheritFile := range loadedFixture.Inherits {
		if err := f.loadFile(inheritFile); err != nil {
			return err
		}
	}

	// loadedFixture.templates preserves declaration order.
	for _, template := range loadedFixture.Templates {
		name, ok := template.Key.(string)
		if !ok {
			return errors.New("expected template name")
		}
		if _, ok := f.refsDefinition[name]; ok {
			return fmt.Errorf("unable to load template %s: duplicating ref name", name)
		}
		fields, ok := yamlcompat.Normalize(template.Value).(map[string]any)
		if !ok {
			return fmt.Errorf("expected map as template %s", name)
		}
		row := make(Row, len(fields))
		maps.Copy(row, fields)
		if base, ok := row["$extend"]; ok {
			base, ok := base.(string)
			if !ok {
				return errors.New("expected template name in $extend")
			}
			baseRow, err := f.resolveReference(f.refsDefinition, base)
			if err != nil {
				return err
			}
			maps.Copy(baseRow, row)
			row = baseRow
		}
		f.refsDefinition[name] = row
	}
	doc.exports = loadedFixture.Exports
	// loadedFixture.tables preserves declaration order.
	for _, sourceTable := range loadedFixture.Tables {
		sourceRows, ok := sourceTable.Value.([]any)
		if !ok {
			return errors.New("expected array at root level")
		}
		rows := make([]Row, len(sourceRows))
		for i := range sourceRows {
			sourceFields, ok := yamlcompat.Normalize(sourceRows[i]).(map[string]any)
			if !ok {
				return errors.New("expected map as table row")
			}
			rows[i] = sourceFields
		}

		name, ok := sourceTable.Key.(string)
		if !ok {
			return errors.New("expected table name")
		}
		doc.tables = append(doc.tables, batch{name, rows})
		f.Tables = append(f.Tables, name)
	}
	f.files = append(f.files, doc)

	return nil
}

// resolveReference finds previously stored reference by its name.
func (f *Plan) resolveReference(refs rowsDict, refName string) (Row, error) {
	target, ok := refs[refName]
	if !ok {
		return nil, fmt.Errorf("record %q is not defined", refName)
	}
	// make a copy of referencing data to prevent spoiling the source
	// by the way removing $-records from base row
	targetCopy := make(Row, len(target))
	for k, v := range target {
		if k == "" || k[0] != '$' {
			targetCopy[k] = v
		}
	}

	return targetCopy, nil
}

// resolveFieldReference finds previously stored reference by name
// and return value of its field.
func (f *Plan) resolveFieldReference(refs rowsDict, ref string) (any, error) {
	parts := strings.SplitN(ref, ".", 2)
	if !strings.HasPrefix(ref, "$") || len(parts) < 2 || len(parts[0]) < 2 || len(parts[1]) < 1 {
		return nil, fmt.Errorf("invalid reference %s, correct form is $refName.field", ref)
	}
	// remove leading $
	refName := parts[0][1:]
	target, ok := refs[refName]
	if !ok {
		return nil, fmt.Errorf("record %q is not defined", refName)
	}
	value, ok := target[parts[1]]
	if !ok {
		return nil, fmt.Errorf("field %q is not available in record %q", parts[1], refName)
	}

	return value, nil
}
