package gonkey

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/lamoda/gonkey/v2/internal/beans"
)

// WithAllure writes reports to dir in v1 (XML) or v2 (JSON, default) format.
func WithAllure(dir, format string) Option {
	return func(o *runOptions) error {
		if dir == "" {
			return errors.New("Allure directory is required")
		}
		o.allureDir = dir
		o.allureFormat = format

		return nil
	}
}

func (o *runOptions) execute(r *scenarioRunner) error {
	if o.allureDir == "" {
		return r.Run()
	}
	if err := os.MkdirAll(o.allureDir, 0o755); err != nil {
		return err
	}
	switch o.allureFormat {
	case "v1", "xml":
		report := &allureReport{dir: o.allureDir, suite: beans.NewSuite("Gonkey", time.Now())}
		r.AddOutput(report)
		err := r.Run()
		finalErr := report.finalize()
		if err != nil {
			return err
		}

		return finalErr
	case "v2", "json", "":
		r.AddOutput(&allure2Output{reportLocation: o.allureDir, defaultLabels: o.labels})
		return r.Run()
	default:
		return fmt.Errorf("unknown Allure format: %s (supported: v1, v2, xml, json)", o.allureFormat)
	}
}
