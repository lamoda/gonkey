// Package testutils provides small assertion helpers for tests.
package testutils

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

// Assertions reports failed checks and continues the test.
type Assertions struct {
	testing.TB

	require bool
}

// Assert returns helpers that report failures without stopping the test.
func Assert(t testing.TB) Assertions {
	t.Helper()

	return Assertions{TB: t}
}

// Require returns helpers that stop the current test after a failed check.
func Require(t testing.TB) Assertions {
	t.Helper()

	return Assertions{TB: t, require: true}
}

func (a Assertions) NoError(err error, msgAndArgs ...any) bool {
	a.Helper()
	if err == nil {
		return true
	}

	return a.fail("expected no error, got %v%s", err, messageSuffix(msgAndArgs))
}

func (a Assertions) NoErrorG[T any](_ T, err error, msgAndArgs ...any) bool {
	a.Helper()
	if err == nil {
		return true
	}

	return a.fail("expected no error, got %v%s", err, messageSuffix(msgAndArgs))
}

func (a Assertions) Error(err error, msgAndArgs ...any) bool {
	a.Helper()
	if err != nil {
		return true
	}

	return a.fail("expected an error%s", messageSuffix(msgAndArgs))
}

func (a Assertions) Equal(expected, actual any, msgAndArgs ...any) bool {
	a.Helper()
	if reflect.DeepEqual(expected, actual) {
		return true
	}

	return a.fail("not equal: expected %#v, got %#v%s", expected, actual, messageSuffix(msgAndArgs))
}

func (a Assertions) NotEqual(expected, actual any, msgAndArgs ...any) bool {
	a.Helper()
	if !reflect.DeepEqual(expected, actual) {
		return true
	}

	return a.fail("expected values to differ, both were %#v%s", actual, messageSuffix(msgAndArgs))
}

func (a Assertions) True(value bool, msgAndArgs ...any) bool {
	a.Helper()
	if value {
		return true
	}

	return a.fail("expected true%s", messageSuffix(msgAndArgs))
}

func (a Assertions) False(value bool, msgAndArgs ...any) bool {
	a.Helper()
	if !value {
		return true
	}

	return a.fail("expected false%s", messageSuffix(msgAndArgs))
}

func (a Assertions) Empty(value any, msgAndArgs ...any) bool {
	a.Helper()
	if isEmpty(value) {
		return true
	}

	return a.fail("expected empty value, got %#v%s", value, messageSuffix(msgAndArgs))
}

func (a Assertions) NotEmpty(value any, msgAndArgs ...any) bool {
	a.Helper()
	if !isEmpty(value) {
		return true
	}

	return a.fail("expected non-empty value%s", messageSuffix(msgAndArgs))
}

func (a Assertions) Len(value any, expected int, msgAndArgs ...any) bool {
	a.Helper()
	v := reflect.ValueOf(value)
	if v.IsValid() &&
		(v.Kind() == reflect.Array ||
			v.Kind() == reflect.Chan ||
			v.Kind() == reflect.Map ||
			v.Kind() == reflect.Slice ||
			v.Kind() == reflect.String) {
		if v.Len() == expected {
			return true
		}

		return a.fail("expected length %d, got %d%s", expected, v.Len(), messageSuffix(msgAndArgs))
	}

	return a.fail("expected value with length %d, got %#v%s", expected, value, messageSuffix(msgAndArgs))
}

func (a Assertions) Contains(container, item any, msgAndArgs ...any) bool {
	a.Helper()
	if contains(container, item) {
		return true
	}

	return a.fail("expected %#v to contain %#v%s", container, item, messageSuffix(msgAndArgs))
}

func (a Assertions) NotContains(container, item any, msgAndArgs ...any) bool {
	a.Helper()
	if !contains(container, item) {
		return true
	}

	return a.fail("expected %#v not to contain %#v%s", container, item, messageSuffix(msgAndArgs))
}

func (a Assertions) NotNil(value any, msgAndArgs ...any) bool {
	a.Helper()
	if !isNil(value) {
		return true
	}

	return a.fail("expected non-nil value%s", messageSuffix(msgAndArgs))
}

func (a Assertions) Greater(value, threshold any, msgAndArgs ...any) bool {
	a.Helper()
	if comparison, ok := compare(value, threshold); ok && comparison > 0 {
		return true
	}

	return a.fail("expected %#v to be greater than %#v%s", value, threshold, messageSuffix(msgAndArgs))
}

func (a Assertions) GreaterOrEqual(value, threshold any, msgAndArgs ...any) bool {
	a.Helper()
	if comparison, ok := compare(value, threshold); ok && comparison >= 0 {
		return true
	}

	return a.fail("expected %#v to be greater than or equal to %#v%s", value, threshold, messageSuffix(msgAndArgs))
}

func (a Assertions) FileExists(path string, msgAndArgs ...any) bool {
	a.Helper()
	if _, err := os.Stat(path); err == nil {
		return true
	}

	return a.fail("expected file %q to exist%s", path, messageSuffix(msgAndArgs))
}

func (a Assertions) JSONEq(expected, actual string, msgAndArgs ...any) bool {
	a.Helper()
	var expectedValue, actualValue any
	if json.Unmarshal([]byte(expected), &expectedValue) == nil &&
		json.Unmarshal([]byte(actual), &actualValue) == nil &&
		reflect.DeepEqual(expectedValue, actualValue) {
		return true
	}

	return a.fail("JSON values differ: expected %s, got %s%s", expected, actual, messageSuffix(msgAndArgs))
}

func (a Assertions) fail(format string, args ...any) bool {
	a.Helper()
	a.Errorf(format, args...)
	if a.require {
		a.FailNow()
	}

	return false
}

func isEmpty(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Array, reflect.Chan, reflect.Map, reflect.Slice, reflect.String:
		return v.Len() == 0
	default:
		return v.IsZero()
	}
}

func isNil(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

func contains(container, item any) bool {
	if container == nil {
		return false
	}
	v := reflect.ValueOf(container)
	switch v.Kind() {
	case reflect.String:
		needle, ok := item.(string)

		return ok && strings.Contains(v.String(), needle)
	case reflect.Map:
		key := reflect.ValueOf(item)

		return key.IsValid() && key.Type().AssignableTo(v.Type().Key()) && v.MapIndex(key).IsValid()
	case reflect.Array, reflect.Slice:
		for i := range v.Len() {
			if reflect.DeepEqual(v.Index(i).Interface(), item) {
				return true
			}
		}
	default:
		panic("unhandled default case")
	}

	return false
}

func compare(left, right any) (int, bool) {
	l, r := reflect.ValueOf(left), reflect.ValueOf(right)
	if !l.IsValid() || !r.IsValid() || l.Type() != r.Type() {
		return 0, false
	}
	switch l.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if l.Int() < r.Int() {
			return -1, true
		}
		if l.Int() > r.Int() {
			return 1, true
		}

		return 0, true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		if l.Uint() < r.Uint() {
			return -1, true
		}
		if l.Uint() > r.Uint() {
			return 1, true
		}

		return 0, true
	case reflect.Float32, reflect.Float64:
		if l.Float() < r.Float() {
			return -1, true
		}
		if l.Float() > r.Float() {
			return 1, true
		}

		return 0, true
	case reflect.String:
		return strings.Compare(l.String(), r.String()), true
	default:
		return 0, false
	}
}

func messageSuffix(args []any) string {
	if len(args) == 0 {
		return ""
	}
	if format, ok := args[0].(string); ok && len(args) > 1 {
		return ": " + fmt.Sprintf(format, args[1:]...)
	}

	return ": " + fmt.Sprint(args...)
}
