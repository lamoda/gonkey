package gonkey

import (
	"encoding/json"
	"fmt"
	"net/textproto"
	"strings"

	"github.com/lamoda/gonkey/v2/compare"
)

type bodyChecker struct{}

func (c bodyChecker) Check(t *Test, result *Result) ([]error, error) {
	var errs []error
	var foundResponse bool

	if expectedBody, ok := t.Responses[result.ResponseStatusCode]; ok {
		foundResponse = true
		switch {
		case strings.Contains(result.ResponseContentType, "json") && expectedBody != "":
			checkErrs, err := compareJsonBody(t, expectedBody, result)
			if err != nil {
				return nil, err
			}
			errs = append(errs, checkErrs...)
		case strings.Contains(result.ResponseContentType, "xml") && expectedBody != "":
			checkErrs, err := compareXmlBody(t, expectedBody, result)
			if err != nil {
				return nil, err
			}
			errs = append(errs, checkErrs...)
		default:
			compareErrs := compare.Compare(expectedBody, result.ResponseBody, compare.Params{})
			for _, err := range compareErrs {
				errs = append(errs, newBodyErrorWithCause(err, "%s", err))
			}
		}
	}

	if !foundResponse {
		expectedCodes := getExpectedStatusCodes(t.Responses)
		err := newStatusCodeError(expectedCodes[0], result.ResponseStatusCode)
		errs = append(errs, err)
	}

	return errs, nil
}

func getExpectedStatusCodes(responses map[int]string) []int {
	codes := make([]int, 0, len(responses))
	for code := range responses {
		codes = append(codes, code)
	}

	return codes
}

func compareJsonBody(t *Test, expectedBody string, result *Result) ([]error, error) {
	var expected any
	if err := json.Unmarshal([]byte(expectedBody), &expected); err != nil {
		return nil, fmt.Errorf(
			"invalid JSON in response for test %s (status %d): %s",
			t.Name,
			result.ResponseStatusCode,
			err.Error(),
		)
	}

	var actual any
	if err := json.Unmarshal([]byte(result.ResponseBody), &actual); err != nil {
		return []error{newBodyErrorWithCause(err, "could not parse response")}, nil
	}

	params := compare.Params{
		IgnoreValues:         t.ComparisonParams.IgnoreValues,
		IgnoreArraysOrdering: t.ComparisonParams.IgnoreArraysOrdering,
		DisallowExtraFields:  t.ComparisonParams.DisallowExtraFields,
	}

	compareErrs := compare.Compare(expected, actual, params)
	errs := make([]error, 0, len(compareErrs))
	for _, err := range compareErrs {
		errs = append(errs, newBodyErrorWithCause(err, "%s", err))
	}

	return errs, nil
}

func compareXmlBody(t *Test, expectedBody string, result *Result) ([]error, error) {
	expected, err := compare.ParseXML(expectedBody)
	if err != nil {
		return nil, fmt.Errorf(
			"invalid XML in response for test %s (status %d): %s",
			t.Name,
			result.ResponseStatusCode,
			err.Error(),
		)
	}

	actual, err := compare.ParseXML(result.ResponseBody)
	if err != nil {
		return []error{newBodyErrorWithCause(err, "could not parse response")}, nil
	}
	params := compare.Params{
		IgnoreValues:         t.ComparisonParams.IgnoreValues,
		IgnoreArraysOrdering: t.ComparisonParams.IgnoreArraysOrdering,
		DisallowExtraFields:  t.ComparisonParams.DisallowExtraFields,
	}

	compareErrs := compare.Compare(expected, actual, params)
	errs := make([]error, 0, len(compareErrs))
	for _, err := range compareErrs {
		errs = append(errs, newBodyErrorWithCause(err, "%s", err))
	}

	return errs, nil
}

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
