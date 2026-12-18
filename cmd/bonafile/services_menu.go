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
		case 'A':
			if selected > 0 {
				selected--
			}
		case 'B':
			if selected+1 < len(statuses) {
				selected++
			}
		case 'd', 'D':
			if err := inspectService(ctx, controller, statuses[selected], reader, output); err != nil {
				return err
			}
		case 'r', 'R':
			statuses = controller.Status(ctx)
			if selected >= len(statuses) {
				selected = len(statuses) - 1
			}
		case '\r', '\n':
			if err := restore(); err != nil {
				return err
			}
			style := styleFor(output)
			_, _ = fmt.Fprintf(output, "\n%s %s…\n", style.muted("Updating"), style.brand(titleCase(statuses[selected].Label)))
			operationContext, cancel := context.WithTimeout(ctx, operationTimeout)
			message, actionErr := controller.Toggle(operationContext, statuses[selected].Name, !statuses[selected].Running)
			cancel()
			if actionErr != nil {
				_, _ = fmt.Fprintf(output, "\n%s %v\n", style.error("Service update failed:"), actionErr)
			} else {
				_, _ = fmt.Fprintln(output, style.success(message))
			}
			_, _ = fmt.Fprint(output, "\nPress Enter to return to the services list.")
			if _, err := reader.ReadString('\n'); err != nil {
				return err
			}
			statuses = controller.Status(ctx)
			if selected >= len(statuses) {
				selected = len(statuses) - 1
			}
			restore, err = enableRawTerminal(input)
			if err != nil {
				return err
			}
		}
	}
}

func drawServices(output io.Writer, statuses []services.Status, selected int) error {
	style := styleFor(output)
	if _, err := fmt.Fprintf(output, "\033[H\033[2J%s\n\n%s\n\n", style.brand("Bonafile Services"), style.muted("↑/↓ select   Enter seed/start or stop   d details   r refresh   q quit")); err != nil {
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
		label := status.Label
		if label == "" {
			label = status.Name
		}
		name := strings.ToUpper(label[:1]) + label[1:]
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
