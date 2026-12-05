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
			merged, mergeErr := mergeMappingKeys(mappings, input.Key)
			if mergeErr != nil {
				return nil, mergeErr
			}
			result.Content[i+1] = merged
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

// mergeMappingKeys overlays mapping entries from left to right. Values are
// kept whole so an explicitly overridden service definition replaces its base
// definition, as it did when yaml.v2 decoded the mocks field into a Go map.
func mergeMappingKeys(mappings []*yaml.Node, keyFor func(*yaml.Node) (any, error)) (*yaml.Node, error) {
	base := *mappings[0]
	base.Anchor = ""
	base.Content = append([]*yaml.Node(nil), mappings[0].Content...)

	seen := make(map[any]struct{}, len(base.Content)/2)
	for i := 0; i+1 < len(base.Content); i += 2 {
		key, err := keyFor(base.Content[i])
		if err == nil {
			seen[key] = struct{}{}
		}
	}

	for _, mapping := range mappings[1:] {
		for i := 0; i+1 < len(mapping.Content); i += 2 {
			key, err := keyFor(mapping.Content[i])
			if err != nil {
				continue
			}
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			base.Content = append(base.Content, mapping.Content[i], mapping.Content[i+1])
		}
	}

	return &base, nil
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
