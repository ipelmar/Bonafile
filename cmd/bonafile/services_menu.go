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

	"github.com/ipelmar/bonafile/internal/services"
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
			if selected < len(statuses)-1 {
				selected++
			}
		case 'r', 'R':
			statuses = controller.Status(ctx)
		case '\r', '\n':
			if err := restore(); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(output, "\nUpdating %s service...\n", titleCase(statuses[selected].Name))
			operationContext, cancel := context.WithTimeout(ctx, operationTimeout)
			message, actionErr := controller.Toggle(operationContext, statuses[selected].Name, !statuses[selected].Running)
			cancel()
			if actionErr != nil {
				_, _ = fmt.Fprintf(output, "\nService update failed: %v\n", actionErr)
			} else {
				_, _ = fmt.Fprintln(output, message)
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
	noColor := os.Getenv("NO_COLOR") != ""
	if _, err := fmt.Fprint(output, "\033[H\033[2JBonafile Services\n\n↑/↓ select   Enter start/stop   r refresh   q quit\n\n"); err != nil {
		return err
	}
	for index, status := range statuses {
		marker := "[OFF]"
		if status.Running {
			marker = "[ON]"
		}
		if !noColor {
			color := "\033[31m"
			if status.Running {
				color = "\033[32m"
			}
			marker = color + marker + "\033[0m"
		}
		prefix := "  "
		if index == selected {
			prefix = "> "
		}
		name := strings.ToUpper(status.Name[:1]) + status.Name[1:]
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
