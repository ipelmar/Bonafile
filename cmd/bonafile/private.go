package main

import (
	"context"
	"fmt"
	"github.com/ipelmar/bonafile/src/chain"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/ipelmar/bonafile/src/project"
	"golang.org/x/sys/unix"
)

func unlockCheckout(ctx context.Context, service *project.Service, name string) (context.Context, error) {
	if !project.IsPrivate(name) {
		return ctx, nil
	}
	password, err := privatePassword()
	if err != nil {
		return ctx, err
	}
	token, _, err := service.UnlockPrivate(ctx, name, password)
	if err != nil {
		return ctx, err
	}
	return project.WithPrivateKey(ctx, token)
}

func privatePassword() (string, error) {
	if password := os.Getenv("BONAFILE_PROJECT_PASSWORD"); password != "" {
		return password, nil
	}
	terminal, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", fmt.Errorf("set BONAFILE_PROJECT_PASSWORD or use an interactive terminal: %w", err)
	}
	defer terminal.Close()
	fd := int(terminal.Fd())
	settings, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return "", err
	}
	hidden := *settings
	hidden.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &hidden); err != nil {
		return "", err
	}
	defer unix.IoctlSetTermios(fd, unix.TCSETS, settings)
	fmt.Fprint(terminal, "Project password: ")
	var password [1026]byte
	n, err := terminal.Read(password[:])
	fmt.Fprintln(terminal)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(password[:n]), "\r\n"), nil
}

func privateBranch(ctx context.Context, service *project.Service, manifest, endpoint, root, label string, client *http.Client) (string, error) {
	if label == "main" || label == root {
		return root, nil
	}
	if strings.Contains(label, "@") {
		return label, nil
	}
	branches, err := chain.RepositoryBranches(ctx, manifest, endpoint, root, client)
	if err != nil {
		return "", err
	}
	id := root + "@" + label
	if slices.Contains(branches, id) {
		return id, nil
	}
	var matched string
	for _, branch := range branches {
		display, err := service.ReadPrivateLabel(ctx, branch)
		if err != nil || display != label {
			continue
		}
		if matched != "" {
			return "", fmt.Errorf("multiple private branches named %q; use the ID from bonafile branch", label)
		}
		matched = branch
	}
	if matched == "" {
		return "", fmt.Errorf("unknown private branch %q; run bonafile branch", label)
	}
	return matched, nil
}
