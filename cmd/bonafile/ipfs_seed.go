package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"strings"
	"time"

	"github.com/ipelmar/bonafile/internal/daemon"
	"github.com/ipelmar/bonafile/internal/ipfs"
)

func runSeed(ctx context.Context, args []string, endpoint string, store *ipfs.Kubo, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: bonafile ipfs seed on|off|status")
	}
	manager, err := daemon.New()
	if err != nil {
		return err
	}
	pid, managed, err := manager.Status("ipfs")
	if err != nil {
		return err
	}
	switch args[0] {
	case "on":
		if managed {
			_, err := fmt.Fprintf(stdout, "IPFS seeding is on (Kubo PID %d).\n", pid)
			return err
		}
		if err := store.Ready(ctx); err == nil {
			_, err := fmt.Fprintln(stdout, "Kubo is already running outside Bonafile. Its pinned content is available while that node stays online.")
			return err
		}
		binary, err := exec.LookPath("ipfs")
		if err != nil {
			return errors.New("Kubo is unavailable; install Kubo and make `ipfs` available on PATH")
		}
		pid, err = manager.Start("ipfs", binary, []string{"daemon"})
		if err != nil {
			return err
		}
		readyContext, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		ticker := time.NewTicker(300 * time.Millisecond)
		defer ticker.Stop()
		for {
			if err := store.Ready(readyContext); err == nil {
				_, writeErr := fmt.Fprintf(stdout, "IPFS seeding is on (Kubo PID %d).\n", pid)
				return writeErr
			}
			select {
			case <-readyContext.Done():
				return fmt.Errorf("Kubo did not become ready at %s; see %s", endpoint, manager.LogPath("ipfs"))
			case <-ticker.C:
			}
		}
	case "off":
		if managed {
			stopped, err := manager.Stop("ipfs")
			if err != nil {
				return err
			}
			if stopped {
				_, err = fmt.Fprintln(stdout, "IPFS seeding is off. Pinned content remains on disk and will be available when Kubo starts again.")
				return err
			}
		}
		if err := store.Ready(ctx); err != nil {
			_, err := fmt.Fprintln(stdout, "IPFS seeding is already off.")
			return err
		}
		if !isLoopbackAPI(endpoint) {
			return errors.New("refusing to stop a remote Kubo node; run this command against a local Kubo API")
		}
		if err := store.Shutdown(ctx); err != nil {
			return fmt.Errorf("request Kubo shutdown: %w", err)
		}
		_, err := fmt.Fprintln(stdout, "IPFS seeding is off. Pinned content remains on disk and will be available when Kubo starts again.")
		return err
	case "status":
		if managed {
			_, err := fmt.Fprintf(stdout, "IPFS seeding is on (Kubo PID %d).\nLog: %s\n", pid, manager.LogPath("ipfs"))
			return err
		}
		if err := store.Ready(ctx); err == nil {
			_, err := fmt.Fprintln(stdout, "Kubo is running outside Bonafile; pinned content can be seeded while that node stays online.")
			return err
		}
		_, err := fmt.Fprintln(stdout, "IPFS seeding is off.")
		return err
	default:
		return fmt.Errorf("unknown IPFS seed action %q; use on, off, or status", args[0])
	}
}

func isLoopbackAPI(endpoint string) bool {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}
