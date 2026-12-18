package gonkey

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// mockInfo contains information about a mock service.
type mockInfo struct {
	ServiceName   string
	Strategy      string
	Endpoints     []string
	EndpointCount int // для краткого отображения в Setup
	StepsCount    int // для sequence
}

// extractMockInfo extracts structured information about mock services.
func extractMocksInfo(mocks map[string]any) []mockInfo {
	if len(mocks) == 0 {
		return nil
	}

	var infos []mockInfo
	for serviceName, def := range mocks {
		info := mockInfo{
			ServiceName: serviceName,
		}

		defMap, ok := def.(map[any]any)
		if !ok {
			info.Strategy = "unknown"
			infos = append(infos, info)

			continue
		}

		if s, ok := defMap["strategy"]; ok {
			if strategyStr, ok := s.(string); ok {
				info.Strategy = strategyStr
				info.Endpoints = extractEndpoints(strategyStr, defMap)
				info.EndpointCount = len(info.Endpoints)

				if strategyStr == strategySequence {
					if seq, ok := defMap[strategySequence].([]any); ok {
						info.StepsCount = len(seq)
					}
				}
			}
		}

		infos = append(infos, info)
	}

	sort.Slice(infos, func(i, j int) bool {
		return infos[i].ServiceName < infos[j].ServiceName
	})

	return infos
}

// extractEndpoints extracts endpoint information based on strategy.
func extractEndpoints(strategy string, def map[any]any) []string {
	var endpoints []string

	switch strategy {
	case "constant", "template":
		if path, ok := def["path"].(string); ok {
			endpoints = []string{path}
		} else {
			endpoints = []string{"/"}
		}

	case "file":
		if filename, ok := def["filename"].(string); ok {
			endpoints = []string{"file: " + filepath.Base(filename)}
		}

	case strategyUriVary:
		if uris, ok := def["uris"].(map[any]any); ok {
			for uri := range uris {
				if uriStr, ok := uri.(string); ok {
					endpoints = append(endpoints, uriStr)
				}
			}
			sort.Strings(endpoints)
		}

	case strategyMethodVary:
		if methods, ok := def["methods"].(map[any]any); ok {
			for method := range methods {
				if methodStr, ok := method.(string); ok {
					endpoints = append(endpoints, methodStr)
				}
			}
			sort.Strings(endpoints)
		}

	case strategyBasedOnRequest:
		if uris, ok := def["uris"].([]any); ok {
			for i := range uris {
				endpoints = append(endpoints, fmt.Sprintf("case %d", i))
			}
		}

	case strategySequence:
		if seq, ok := def[strategySequence].([]any); ok {
			for i := range seq {
				endpoints = append(endpoints, fmt.Sprintf("step %d", i))
			}
		}

	case "nop", "dropRequest":
		endpoints = []string{"-"}
	}

	return endpoints
}

// formatFixturesInfo formats fixture information for display.
func formatFixturesInfo(fixtures []string, multiDb []Fixture) string {
	if len(fixtures) > 0 {
		return fmt.Sprintf("%s (%d files)", strings.Join(fixtures, ", "), len(fixtures))
	}

	if len(multiDb) > 0 {
		var parts []string
		for _, fixture := range multiDb {
			parts = append(parts, fmt.Sprintf("%s: %d files", fixture.DbName, len(fixture.Files)))
		}

		return strings.Join(parts, "; ")
	}

	return ""
}

func formatMockBrief(info mockInfo) string {
	switch info.Strategy {
	case strategySequence:
		if info.StepsCount > 0 {
			return fmt.Sprintf("%s (%s, %d steps)", info.ServiceName, info.Strategy, info.StepsCount)
		}

		return fmt.Sprintf("%s (%s)", info.ServiceName, info.Strategy)

	case strategyUriVary:
		if info.EndpointCount > 0 {
			return fmt.Sprintf("%s (%s, %d endpoints)", info.ServiceName, info.Strategy, info.EndpointCount)
		}

		return fmt.Sprintf("%s (%s)", info.ServiceName, info.Strategy)

	case strategyMethodVary:
		if info.EndpointCount > 0 {
			return fmt.Sprintf("%s (%s, %d methods)", info.ServiceName, info.Strategy, info.EndpointCount)
		}

		return fmt.Sprintf("%s (%s)", info.ServiceName, info.Strategy)

	case strategyBasedOnRequest:
		if info.EndpointCount > 0 {
			return fmt.Sprintf("%s (%s, %d cases)", info.ServiceName, info.Strategy, info.EndpointCount)
		}

		return fmt.Sprintf("%s (%s)", info.ServiceName, info.Strategy)

	default:
		// constant, template, file, nop, dropRequest
		return fmt.Sprintf("%s (%s)", info.ServiceName, info.Strategy)
	}
}

const (
	strategySequence       = "sequence"
	strategyUriVary        = "uriVary"
	strategyMethodVary     = "methodVary"
	strategyBasedOnRequest = "basedOnRequest"
)
