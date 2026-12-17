package yamlcompat

import (
	"fmt"

	"go.yaml.in/yaml/v4"
	"go.yaml.in/yaml/v4/plugin/mergekey"
)

// MapItem is one key/value pair in an ordered YAML mapping.
type MapItem struct {
	Key   any
	Value any
}

// MapSlice preserves YAML mapping order for fixture loaders.
type MapSlice []MapItem

// UnmarshalYAML preserves mapping order while decoding entries into Go values.
func (items *MapSlice) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("expected YAML mapping, got node kind %d", node.Kind)
	}

	result := make(MapSlice, 0, len(node.Content)/2)
	for i := 0; i < len(node.Content); i += 2 {
		var key, value any
		if err := node.Content[i].Load(&key, yaml.WithUniqueKeys(false)); err != nil {
			return err
		}
		if err := node.Content[i+1].Load(&value, yaml.WithUniqueKeys(false)); err != nil {
			return err
		}
		result = append(result, MapItem{Key: key, Value: value})
	}

	*items = result

	return nil
}

// Unmarshal retains yaml.v2's first-document and duplicate-key behavior while
// decoding with yaml.v4.
func Unmarshal(data []byte, out any) error {
	return yaml.Load(
		data,
		out,
		yaml.WithUniqueKeys(false),
		yaml.WithSingleDocument(),
	)
}

// UnmarshalTestDefinitions also retains yaml.v2's map reuse behavior for the
// top-level mocks field when a test definition merges from an anchor.
func UnmarshalTestDefinitions(data []byte, out any) error {
	return yaml.Load(
		data,
		out,
		yaml.WithPlugin(legacyMergeKey{delegate: mergekey.New()}),
		yaml.WithUniqueKeys(false),
		yaml.WithSingleDocument(),
	)
}

// legacyMergeKey matches yaml.v2's behavior when test definitions merge their
// top-level mocks map: service definitions from the base mapping are retained
// unless the test overrides that service. The v4 merge-key plugin otherwise
// replaces the entire mocks mapping when the key is explicitly present.
type legacyMergeKey struct {
	delegate *mergekey.Plugin
}

func (p legacyMergeKey) MergeKeyConfig() yaml.MergeKeyConfig {
	return p.delegate.MergeKeyConfig()
}

func (p legacyMergeKey) MergeMappings(input yaml.MergeKeyInput) (*yaml.Node, error) {
	result, err := p.delegate.MergeMappings(input)
	if err != nil {
		return nil, err
	}

	for i := 0; i+1 < len(result.Content); i += 2 {
		key, err := input.Key(result.Content[i])
		if err != nil || key != "mocks" {
			continue
		}

		var mappings []*yaml.Node
		for _, source := range append([]*yaml.Node{input.Target}, input.Sources...) {
			for j := 0; j+1 < len(source.Content); j += 2 {
				sourceKey, keyErr := input.Key(source.Content[j])
				if keyErr != nil || sourceKey != "mocks" {
					continue
				}
				if mapping := dereferenceMapping(source.Content[j+1]); mapping != nil {
					mappings = append(mappings, mapping)
				}
			}
		}

		if len(mappings) > 1 {
			// Let the YAML decoder resolve each mocks mapping's own merge
			// directives before applying first-source precedence to services.
			result.Content[i+1] = &yaml.Node{
				Kind: yaml.MappingNode,
				Content: []*yaml.Node{
					{Kind: yaml.ScalarNode, Tag: "!!merge", Value: "<<"},
					{Kind: yaml.SequenceNode, Content: mappings},
				},
			}
		}
	}

	return result, nil
}

func dereferenceMapping(node *yaml.Node) *yaml.Node {
	if node != nil && node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}

	return node
}

// Normalize recursively converts YAML mappings into string-keyed maps.
func Normalize(value any) any {
	switch value := value.(type) {
	case map[any]any:
		result := make(map[string]any, len(value))
		for key, nestedValue := range value {
			result[fmt.Sprint(key)] = Normalize(nestedValue)
		}

		return result
	case map[string]any:
		for key, nestedValue := range value {
			value[key] = Normalize(nestedValue)
		}

		return value
	case []any:
		for i := range value {
			value[i] = Normalize(value[i])
		}

		return value
	default:
		return value
	}
}
