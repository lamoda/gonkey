package gonkey

import (
	"net/textproto"

	"github.com/lamoda/gonkey/v2/compare"
)

type headerChecker struct{}

func (c headerChecker) Check(t *Test, result *Result) ([]error, error) {
	expectedHeaders, ok := t.ResponseHeaders[result.ResponseStatusCode]
	if !ok || len(expectedHeaders) == 0 {
		return nil, nil
	}

	var errs []error
	for k, v := range expectedHeaders {
		k = textproto.CanonicalMIMEHeaderKey(k)
		actualValues, ok := result.ResponseHeaders[k]
		if !ok {
			errs = append(errs, newHeaderError("response does not include expected header %s", k))

			continue
		}
		found := false
		for _, actualValue := range actualValues {
			e := compare.Compare(v, actualValue, compare.Params{})
			if len(e) == 0 {
				found = true
			}
		}
		if !found {
			errs = append(errs, newHeaderError("response header %s value does not match expected %s", k, v))
		}
	}

	return errs, nil
}
