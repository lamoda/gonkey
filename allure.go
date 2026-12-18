package gonkey

import (
	"errors"
	"fmt"
	"os"
)

// AllureMetadata contains metadata for Allure 2 reports and TMS integration.
type AllureMetadata struct {
	Links      []AllureLink      `json:"links" yaml:"links"`
	Labels     []AllureLabel     `json:"labels" yaml:"labels"`
	Parameters []AllureParameter `json:"parameters" yaml:"parameters"`
}

type AllureLink struct {
	Name string `json:"name" yaml:"name"`
	URL  string `json:"url" yaml:"url"`
	Type string `json:"type" yaml:"type"`
}

type AllureLabel struct {
	Name  string `json:"name" yaml:"name"`
	Value string `json:"value" yaml:"value"`
}

type AllureParameter struct {
	Name  string `json:"name" yaml:"name"`
	Value string `json:"value" yaml:"value"`
}

// WithAllureLabels adds default Allure 2 labels. Scenario labels take precedence.
func WithAllureLabels(labels ...AllureLabel) Option {
	return func(opts *runOptions) error {
		for _, label := range labels {
			if label.Name != "" && label.Value != "" {
				opts.labels = upsertAllureLabel(opts.labels, label.Name, label.Value)
			}
		}

		return nil
	}
}

func upsertAllureLabel(labels []AllureLabel, name, value string) []AllureLabel {
	for i := range labels {
		if labels[i].Name == name {
			labels[i].Value = value

			return labels
		}
	}

	return append(labels, AllureLabel{Name: name, Value: value})
}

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
		report := newAllureXML(o.allureDir)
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
