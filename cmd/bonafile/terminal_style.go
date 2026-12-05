package main

import (
	"io"
	"os"
	"strings"
)

type terminalStyle struct {
	enabled bool
}

func styleFor(output io.Writer) terminalStyle {
	if _, disabled := os.LookupEnv("NO_COLOR"); disabled || strings.EqualFold(os.Getenv("TERM"), "dumb") {
		return terminalStyle{}
	}
	file, ok := output.(*os.File)
	return terminalStyle{enabled: ok && isTerminal(file)}
}

func (s terminalStyle) paint(code, value string) string {
	if !s.enabled {
		return value
	}
	return "\x1b[" + code + "m" + value + "\x1b[0m"
}

func (s terminalStyle) brand(value string) string   { return s.paint("1;96", value) }
func (s terminalStyle) heading(value string) string { return s.paint("1;96", value) }
func (s terminalStyle) muted(value string) string   { return s.paint("2;37", value) }
func (s terminalStyle) success(value string) string { return s.paint("1;92", value) }
func (s terminalStyle) warning(value string) string { return s.paint("93", value) }
func (s terminalStyle) error(value string) string   { return s.paint("1;91", value) }
func (s terminalStyle) hash(value string) string    { return s.paint("93", value) }
