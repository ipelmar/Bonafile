package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/ipelmar/bonafile/src/services"
)

func runServicesMenu(ctx context.Context, operationTimeout time.Duration, controller *services.Controller, input *os.File, output io.Writer) error {
	if _, err := input.Stat(); err != nil {
		return err
	}
	if !isTerminal(input) {
		return errors.New("`bonafile services` needs an interactive terminal")
	}
	reader := bufio.NewReader(input)
	statuses := controller.Status(ctx)
	selected := 0
	restore, err := enableRawTerminal(input)
	if err != nil {
		return err
	}
	defer func() { _ = restore() }()

	for {
		if err := drawServices(output, statuses, selected); err != nil {
			return err
		}
		key, err := readMenuKey(reader)
		if err != nil {
			return err
		}
		switch key {
		case 'q', 'Q':
			_ = restore()
			_, err := fmt.Fprintln(output, "Services menu closed.")
			return err
		case 'A', 'B':
			// There is only one service stack to toggle.
		case 'r', 'R':
			statuses = controller.Status(ctx)
		case '\r', '\n':
			if err := restore(); err != nil {
				return err
			}
			style := styleFor(output)
			_, _ = fmt.Fprintf(output, "\n%s %s…\n", style.muted("Updating"), style.brand(titleCase(statuses[selected].Name)))
			operationContext, cancel := context.WithTimeout(ctx, operationTimeout)
			message, actionErr := controller.Toggle(operationContext, statuses[selected].Name, !statuses[selected].Running)
			cancel()
			if actionErr != nil {
				_, _ = fmt.Fprintf(output, "\n%s %v\n", style.error("Service update failed:"), actionErr)
			} else {
				_, _ = fmt.Fprintln(output, style.success(message))
			}
			statuses = controller.Status(ctx)
			_, _ = fmt.Fprint(output, "\nPress Enter to return to the services list.")
			_, _ = reader.ReadString('\n')
			restore, err = enableRawTerminal(input)
			if err != nil {
				return err
			}
		}
	}
}

func drawServices(output io.Writer, statuses []services.Status, selected int) error {
	style := styleFor(output)
	if _, err := fmt.Fprintf(output, "\033[H\033[2J%s\n\n%s\n\n", style.brand("Bonafile Services"), style.muted("Enter start/stop   r refresh   q quit")); err != nil {
		return err
	}
	for index, status := range statuses {
		marker := style.error("[OFF]")
		if status.Running {
			marker = style.success("[ON]")
		}
		prefix := "  "
		if index == selected {
			prefix = "> "
		}
		name := strings.ToUpper(status.Name[:1]) + status.Name[1:]
		if index == selected {
			name = style.brand(name)
		} else {
			name = style.muted(name)
		}
		if _, err := fmt.Fprintf(output, "%s%-10s %s  %s\n", prefix, name, marker, status.Details); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintln(output)
	return err
}

func titleCase(value string) string {
	if value == "" {
		return value
	}
	return strings.ToUpper(value[:1]) + value[1:]
}

func readMenuKey(reader *bufio.Reader) (byte, error) {
	key, err := reader.ReadByte()
	if err != nil || key != 27 {
		return key, err
	}
	bracket, err := reader.ReadByte()
	if err != nil {
		return key, err
	}
	if bracket != '[' {
		return 27, nil
	}
	return reader.ReadByte()
}
