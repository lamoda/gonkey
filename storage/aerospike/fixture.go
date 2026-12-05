package aerospike

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"go.yaml.in/yaml/v4"
)

type FixtureClient interface {
	Truncate(set string) error
	InsertBinMap(set, key string, binMap map[string]interface{}) error
}

type LoaderAerospike struct {
	client   FixtureClient
	location string
	debug    bool
}

type (
	binMap map[string]interface{}
	set    map[string]binMap
)

type fixture struct {
	Inherits  []string
	Sets      yamlMapSlice
	Templates yamlMapSlice
}

type yamlMapItem struct {
	Key   any
	Value any
}

type yamlMapSlice []yamlMapItem

func (items *yamlMapSlice) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("expected YAML mapping, got node kind %d", node.Kind)
	}

	result := make(yamlMapSlice, 0, len(node.Content)/2)
	for i := 0; i < len(node.Content); i += 2 {
		var key, value any
		if err := node.Content[i].Load(&key, yaml.WithUniqueKeys(false)); err != nil {
			return err
		}
		if err := node.Content[i+1].Load(&value, yaml.WithUniqueKeys(false)); err != nil {
			return err
		}
		result = append(result, yamlMapItem{Key: key, Value: value})
	}

	*items = result

	return nil
}

type loadedSet struct {
	name string
	data set
}
type loadContext struct {
	files          []string
	sets           []loadedSet
	refsDefinition set
}

func NewLoader(client FixtureClient, location string, debug bool) *LoaderAerospike {
	return &LoaderAerospike{
		client:   client,
		location: location,
		debug:    debug,
	}
}

func (l *LoaderAerospike) Load(names []string) error {
	ctx := loadContext{
		refsDefinition: make(set),
	}

	// Gather data from files.
	for _, name := range names {
		err := l.loadFile(name, &ctx)
		if err != nil {
			return fmt.Errorf("unable to load fixture %s: %s", name, err.Error())
		}
	}

	return l.loadSets(&ctx)
}

func (l *LoaderAerospike) loadFile(name string, ctx *loadContext) error {
	candidates := []string{
		l.location + "/" + name,
		l.location + "/" + name + ".yml",
		l.location + "/" + name + ".yaml",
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
	// skip previously loaded files
	if inArray(file, ctx.files) {
		return nil
	}
	if l.debug {
		fmt.Println("Loading", file)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	ctx.files = append(ctx.files, file)

	return l.loadYml(data, ctx)
}

func (l *LoaderAerospike) loadYml(data []byte, ctx *loadContext) error {
	// read yml into struct
	var loadedFixture fixture
	if err := yaml.Load(data, &loadedFixture, yaml.WithUniqueKeys(false), yaml.WithSingleDocument()); err != nil {
		return err
	}

	// load inherits
	for _, inheritFile := range loadedFixture.Inherits {
		if err := l.loadFile(inheritFile, ctx); err != nil {
			return err
		}
	}

	// loadedFixture.templates
	// yamlMapSlice preserves the order of template definitions.
	for _, template := range loadedFixture.Templates {
		name := template.Key.(string)
		if _, ok := ctx.refsDefinition[name]; ok {
			return fmt.Errorf("unable to load template %s: duplicating ref name", name)
		}

		binMap, err := binMapFromValue(template)
		if err != nil {
			return err
		}

		if base, ok := binMap["$extend"]; ok {
			baseName := base.(string)
			baseBinMap, err := l.resolveReference(ctx.refsDefinition, baseName)
			if err != nil {
				return err
			}
			for k, v := range binMap {
				baseBinMap[k] = v
			}
			binMap = baseBinMap
		}
		ctx.refsDefinition[name] = binMap
		if l.debug {
			marshalled, _ := json.Marshal(binMap)
			fmt.Printf("Populating ref %s as %s from template\n", name, string(marshalled))
		}
	}

	// loadedFixture.sets
	// yamlMapSlice preserves the order of set definitions.
	for _, yamlSet := range loadedFixture.Sets {
		set, err := setFromYaml(yamlSet)
		if err != nil {
			return err
		}
		lt := loadedSet{
			name: yamlSet.Key.(string),
			data: set,
		}
		ctx.sets = append(ctx.sets, lt)
	}

	return nil
}

func setFromYaml(mapItem yamlMapItem) (set, error) {
	entries, ok := normalizeAerospikeYAMLValue(mapItem.Value).(map[string]any)
	if !ok {
		return nil, errors.New("expected map/array as set")
	}

	set := make(set, len(entries))
	for key, value := range entries {
		binmap, err := binMapFromValue(value)
		if err != nil {
			return nil, err
		}
		set[key] = binmap
	}

	return set, nil
}

func binMapFromValue(mapItemValue interface{}) (binMap, error) {
	if item, ok := mapItemValue.(yamlMapItem); ok {
		mapItemValue = item.Value
	}
	bins, ok := normalizeAerospikeYAMLValue(mapItemValue).(map[string]any)
	if !ok {
		return nil, errors.New("expected map/array as binmap")
	}

	return binMap(bins), nil
}

func normalizeAerospikeYAMLValue(value any) any {
	switch value := value.(type) {
	case int:
		if value >= 0 {
			return uint64(value)
		}

		return value
	case int64:
		if value >= 0 {
			return uint64(value)
		}

		return value
	case map[any]any:
		result := make(map[string]any, len(value))
		for key, nestedValue := range value {
			result[fmt.Sprint(key)] = normalizeAerospikeYAMLValue(nestedValue)
		}

		return result
	case map[string]any:
		for key, nestedValue := range value {
			value[key] = normalizeAerospikeYAMLValue(nestedValue)
		}

		return value
	case []any:
		for i := range value {
			value[i] = normalizeAerospikeYAMLValue(value[i])
		}

		return value
	default:
		return value
	}
}

func (l *LoaderAerospike) loadSets(ctx *loadContext) error {
	// truncate first
	truncatedSets := make(map[string]bool)
	for _, s := range ctx.sets {
		if _, ok := truncatedSets[s.name]; ok {
			// already truncated
			continue
		}
		if err := l.truncateSet(s.name); err != nil {
			return err
		}
		truncatedSets[s.name] = true
	}

	// then load data
	for _, s := range ctx.sets {
		if len(s.data) == 0 {
			continue
		}
		if err := l.loadSet(ctx, s); err != nil {
			return fmt.Errorf("failed to load set '%s' because:\n%s", s.name, err)
		}
	}

	return nil
}

// truncateTable truncates table
func (l *LoaderAerospike) truncateSet(name string) error {
	return l.client.Truncate(name)
}

func (l *LoaderAerospike) loadSet(ctx *loadContext, set loadedSet) error {
	// $extend keyword allows, to import values from a named row
	for key, binMap := range set.data {
		if _, ok := binMap["$extend"]; !ok {
			continue
		}
		baseName := binMap["$extend"].(string)
		baseBinMap, err := l.resolveReference(ctx.refsDefinition, baseName)
		if err != nil {
			return err
		}
		for k, v := range binMap {
			baseBinMap[k] = v
		}
		set.data[key] = baseBinMap
	}

	for key, binmap := range set.data {
		err := l.client.InsertBinMap(set.name, key, binmap)
		if err != nil {
			return err
		}
	}

	return nil
}

// resolveReference finds previously stored reference by its name
func (l *LoaderAerospike) resolveReference(refs set, refName string) (binMap, error) {
	target, ok := refs[refName]
	if !ok {
		return nil, fmt.Errorf("undefined reference %s", refName)
	}
	// make a copy of referencing data to prevent spoiling the source
	// by the way removing $-records from base row
	targetCopy := make(binMap, len(target))
	for k, v := range target {
		if k == "" || k[0] != '$' {
			targetCopy[k] = v
		}
	}

	return targetCopy, nil
}

// inArray checks whether the needle is present in haystack slice
func inArray(needle string, haystack []string) bool {
	for _, e := range haystack {
		if needle == e {
			return true
		}
	}

	return false
}
