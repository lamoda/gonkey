package gonkey

import (
	"fmt"

	"github.com/lamoda/gonkey/v2/internal/jsonpath"
)

func fromResponse(varsToSet map[string]string, body string, isJSON bool) (vars *variableSet, err error) {
	names, paths := split(varsToSet)

	switch {
	case isJSON:
		vars, err = fromJSON(names, paths, body)
		if err != nil {
			return nil, err
		}
	default:
		vars, err = fromPlainText(names, body)
		if err != nil {
			return nil, err
		}
	}

	return vars, nil
}

func fromJSON(names, paths []string, body string) (*variableSet, error) {
	vars := newVariables()

	results := jsonpath.GetMany([]byte(body), paths...)

	for n, res := range results {
		if !res.Exists() {
			return nil,
				fmt.Errorf("path '%s' doesn't exist in given json", paths[n])
		}

		vars.Set(names[n], res.String())
	}

	return vars, nil
}

func fromPlainText(names []string, body string) (*variableSet, error) {
	if len(names) != 1 {
		return nil,
			fmt.Errorf(
				"count of variables for plain-text response should be 1, %d given",
				len(names),
			)
	}

	vars := newVariables()
	vars.Set(names[0], body)

	return vars, nil
}

// split returns keys and values of given map as separate slices.
func split(m map[string]string) (keys, values []string) {
	values = make([]string, 0, len(m))
	keys = make([]string, 0, len(m))

	for k, v := range m {
		keys = append(keys, k)
		values = append(values, v)
	}

	return keys, values
}
