package runner

import (
	"github.com/lamoda/gonkey/v2/internal/testrunner"
	"github.com/lamoda/gonkey/v2/testloader"
)

// VariableFunction generates a string value for a test variable.
//
// Deprecated: Use gonkey.VariableFunction.
type VariableFunction = testrunner.VariableFunction

type Config = testrunner.Config

type Runner = testrunner.Runner

type testExecutor = testrunner.Executor

type testHandler = testrunner.Handler

var (
	errTestSkipped = testrunner.ErrTestSkipped
	errTestBroken  = testrunner.ErrTestBroken
)

func New(config *Config, loader testloader.LoaderInterface, handler testHandler) *Runner {
	return testrunner.New(config, loader, handler)
}
