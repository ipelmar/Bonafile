package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/ipelmar/bonafile/internal/daemon"
)

func runClient(args []string, endpoint, listen, projects, web string, timeout string, webOrigins string, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: bonafile client start|stop|status")
	}
	manager, err := daemon.New()
	if err != nil {
		return err
	}
	switch args[0] {
	case "start":
		executable, err := os.Executable()
		if err != nil {
			return err
		}
		serverArgs := []string{
			"--ipfs-api", endpoint,
			"--listen", listen,
			"--projects", projects,
			"--timeout", timeout,
			"--web", web,
			"--web-origins", webOrigins,
			"serve",
		}
		pid, err := manager.Start("client", executable, serverArgs)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "Bonafile client started in the background (PID %d).\nLog: %s\n", pid, manager.LogPath("client"))
		return err
	case "stop":
		stopped, err := manager.Stop("client")
		if err != nil {
			return err
		}
		if !stopped {
			_, err = fmt.Fprintln(stdout, "Bonafile client is not running.")
			return err
		}
		_, err = fmt.Fprintln(stdout, "Bonafile client stopped.")
		return err
	case "status":
		pid, running, err := manager.Status("client")
		if err != nil {
			return err
		}
		if !running {
			_, err = fmt.Fprintln(stdout, "Bonafile client is stopped.")
			return err
		}
		_, err = fmt.Fprintf(stdout, "Bonafile client is running (PID %d) at http://%s\nLog: %s\n", pid, listen, manager.LogPath("client"))
		return err
	default:
		return fmt.Errorf("unknown client action %q; use start, stop, or status", args[0])
	}
}
