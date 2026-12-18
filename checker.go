package gonkey

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/lamoda/gonkey/v2/internal/eventually"
)

// Checker returns assertion mismatches separately from execution errors.
type Checker interface {
	Check(*Test, *Result) ([]error, error)
}

// ContextChecker can interrupt a storage operation at the assertion deadline.
type ContextChecker interface {
	CheckContext(context.Context, *Test, *Result) ([]error, error)
}

// checkContext passes cancellation to checkers that support it.
func checkContext(ctx context.Context, c Checker, test *Test, result *Result) ([]error, error) {
	if cc, ok := c.(ContextChecker); ok {
		return cc.CheckContext(ctx, test, result)
	}

	return c.Check(test, result)
}

// checkDatabase runs one routed database assertion, retaining its final observation.
func checkDatabase(
	ctx context.Context,
	c Checker,
	test *Test,
	result *Result,
	db DatabaseCheck,
) ([]error, error) {
	policy := db.Eventually
	db.Eventually = nil
	scoped := *test
	scoped.DatabaseChecks = nil
	scoped.DefaultDatabaseCheck = db
	if policy == nil {
		return checkContext(ctx, c, &scoped, result)
	}
	index := len(result.DatabaseResult)
	// Keep the result indices stable, even if a later query is interrupted
	// before it produces rows. Only publish the last complete observation.
	var observation []DatabaseResult
	stats, err := eventually.Run(ctx, *policy, func(ctx context.Context) (error, error) {
		attempt := *result
		attempt.DatabaseResult = result.DatabaseResult[:index:index]
		attempt.Errors = nil
		mismatches, err := checkContext(ctx, c, &scoped, &attempt)
		if len(attempt.DatabaseResult) > index {
			observation = attempt.DatabaseResult[index:]
		}

		return errors.Join(append(mismatches, attempt.Errors...)...), err
	})
	var actual any = "unavailable"
	if len(observation) > 0 {
		actual = observation[len(observation)-1].Response
		result.DatabaseResult = append(result.DatabaseResult, observation...)
	} else {
		// Reserve the reported index for adapters that returned only an error.
		result.DatabaseResult = append(result.DatabaseResult, DatabaseResult{Query: db.Query})
	}
	summary := fmt.Sprintf("DB assertion storage=%q query=%q expected=%v actual=%v %s",
		db.Name, db.Query, db.Response, actual, stats)
	if err != nil {
		failure := &CheckError{
			Category:   ErrorCategoryDatabase,
			Identifier: strconv.Itoa(index),
			Message:    summary,
			Err:        err,
		}

		return []error{failure}, nil
	}
	result.AssertionSummaries = append(result.AssertionSummaries, summary)

	return nil, nil
}
