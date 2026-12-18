package checker_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/checker/response_db"
	"github.com/lamoda/gonkey/v2/models"
)

func TestInterruptedQueryKeepsLastObservation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		c := response_db.NewCheckerWithContextQuery(t.Context(), func(ctx context.Context, _ string) ([]string, error) {
			calls++
			if calls == 2 {
				<-ctx.Done()

				return nil, ctx.Err()
			}

			return []string{`{"status":"pending"}`}, nil
		})
		db := models.DatabaseCheck{
			Name: "orders", Query: "SELECT status", Response: []string{`{"status":"done"}`},
			Eventually: &models.EventuallyPolicy{Timeout: time.Second, Interval: time.Millisecond},
		}
		result := &models.Result{DatabaseResult: []models.DatabaseResult{{Query: "earlier"}}}
		errs, err := checker.CheckDatabase(t.Context(), c, &models.Test{}, result, db)
		if err != nil || len(errs) != 1 || !errors.Is(errs[0], context.DeadlineExceeded) {
			t.Fatal(errs, err)
		}
		var failure *models.CheckError
		if !errors.As(errs[0], &failure) || failure.Identifier != "1" || len(result.DatabaseResult) != 2 {
			t.Fatal(errs, result.DatabaseResult)
		}
		for _, want := range []string{"orders", "pending", "done", "attempts=2", "elapsed=1s", "timeout=1s"} {
			if !strings.Contains(failure.Message, want) {
				t.Errorf("missing %q in %s", want, failure.Message)
			}
		}
	})
}

func TestTerminalStorageError(t *testing.T) {
	calls := 0
	fatal := errors.New("query failed")
	c := response_db.NewCheckerWithQuery(func(string) ([]string, error) {
		calls++

		return nil, fatal
	})
	db := models.DatabaseCheck{
		Query: "bad query", Response: []string{},
		Eventually: &models.EventuallyPolicy{Timeout: time.Second, Interval: time.Millisecond},
	}
	errs, err := checker.CheckDatabase(t.Context(), c, &models.Test{}, &models.Result{}, db)
	if err != nil || len(errs) != 1 || !errors.Is(errs[0], fatal) || calls != 1 {
		t.Fatal(calls, errs, err)
	}
}

type customStorage struct {
	calls int
}

func (c *customStorage) Check(test *models.Test, result *models.Result) ([]error, error) {
	c.calls++
	db := test.DefaultDatabaseCheck
	result.DatabaseResult = append(result.DatabaseResult, models.DatabaseResult{
		Query: db.Query, Response: []string{strconv.Itoa(c.calls)},
	})
	if c.calls < 3 {
		result.Errors = append(result.Errors, errors.New("pending"))

		return []error{errors.New("not ready")}, nil
	}

	return nil, nil
}

func TestLegacyCheckerPublishesOnlyFinalAttempt(t *testing.T) {
	c := &customStorage{}
	db := models.DatabaseCheck{
		Query: "read", Response: []string{"3"},
		Eventually: &models.EventuallyPolicy{Timeout: time.Second, Interval: time.Millisecond},
	}
	result := &models.Result{}
	errs, err := checker.CheckDatabase(t.Context(), c, &models.Test{}, result, db)
	if err != nil || len(errs) != 0 || !result.Passed() || c.calls != 3 {
		t.Fatal(c.calls, errs, err, result.Errors)
	}
	if len(result.DatabaseResult) != 1 || result.DatabaseResult[0].Response[0] != "3" {
		t.Fatal(result.DatabaseResult)
	}
}
