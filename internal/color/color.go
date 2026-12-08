// Package color adds terminal colors to formatted strings and output.
package color

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

type Attribute int

const (
	FgRed     Attribute = 31
	FgGreen   Attribute = 32
	FgYellow  Attribute = 33
	FgCyan    Attribute = 36
	FgHiWhite Attribute = 97
	BgRed     Attribute = 41
	BgGreen   Attribute = 42
)

// NoColor is true when the process output is not a terminal or color is
// disabled through the environment.
var NoColor = os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" || !stdoutIsTerminal()

// Output is the destination used by the print helpers.
var Output io.Writer = os.Stdout

type Color struct {
	attributes []Attribute
}

func New(attributes ...Attribute) *Color {
	return &Color{attributes: attributes}
}

func (c *Color) Sprint(values ...any) string {
	return c.wrap(fmt.Sprint(values...))
}

func (c *Color) Sprintf(format string, values ...any) string {
	return c.wrap(fmt.Sprintf(format, values...))
}

func (c *Color) PrintfFunc() func(format string, values ...any) {
	return func(format string, values ...any) {
		_, _ = fmt.Fprint(Output, c.Sprintf(format, values...))
	}
}

func (c *Color) wrap(value string) string {
	if NoColor || len(c.attributes) == 0 {
		return value
	}
	attributes := make([]string, len(c.attributes))
	for i, attribute := range c.attributes {
		attributes[i] = strconv.Itoa(int(attribute))
	}

	return "\x1b[" + strings.Join(attributes, ";") + "m" + value + "\x1b[0m"
}

func GreenString(format string, values ...any) string {
	return colorString(FgGreen, format, values...)
}

func CyanString(format string, values ...any) string {
	return colorString(FgCyan, format, values...)
}

func YellowString(format string, values ...any) string {
	return colorString(FgYellow, format, values...)
}

func RedString(format string, values ...any) string {
	return colorString(FgRed, format, values...)
}

func colorString(attribute Attribute, format string, values ...any) string {
	color := New(attribute)
	if len(values) == 0 {
		return color.Sprint(format)
	}

	return color.Sprintf(format, values...)
}

func stdoutIsTerminal() bool {
	if os.Stdout == nil {
		return false
	}
	info, err := os.Stdout.Stat()

	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
