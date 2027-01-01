package main

import (
	"errors"
	"fmt"
	"github.com/ipelmar/bonafile/src/project"
	"io"
)

func runSettings(service *project.Service, args []string, out io.Writer) error {
	settings, err := service.Settings()
	if err != nil {
		return err
	}
	if len(args) > 0 {
		if len(args) != 2 || args[0] != "recovery" || (args[1] != "on" && args[1] != "off") {
			return errors.New("usage: bonafile settings [recovery on|off]")
		}
		settings.RecoverInterruptedUpdates = args[1] == "on"
		if err := service.SaveSettings(settings); err != nil {
			return err
		}
	}
	state := "OFF"
	if settings.RecoverInterruptedUpdates {
		state = "ON"
	}
	_, err = fmt.Fprintf(out, "Recover interrupted updates: %s\nLocal preference. Enabling recovery adds durable disk writes and may slow updates.\nExisting journals are always recovered when the project reopens.\n", state)
	return err
}
