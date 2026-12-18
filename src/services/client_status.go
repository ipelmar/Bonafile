package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"syscall"
	"time"

	"github.com/ipelmar/bonafile/src/config"
)

const (
	clientStartupTimeout = 8 * time.Second
	clientStartupPoll    = 100 * time.Millisecond
	clientProbeTimeout   = 400 * time.Millisecond
)

type clientEndpoint struct {
	bonafile bool
	occupied bool
	pid      int
}

func (c *Controller) probeClient(ctx context.Context) clientEndpoint {
	probe, cancel := context.WithTimeout(ctx, clientProbeTimeout)
	defer cancel()
	client := &http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	address := "http://" + c.options.ListenAddress
	request, err := http.NewRequestWithContext(probe, http.MethodGet, address+config.LocalHealthPath, nil)
	if err != nil {
		return clientEndpoint{}
	}
	response, err := client.Do(request)
	if err != nil {
		return clientEndpoint{occupied: !errors.Is(err, syscall.ECONNREFUSED)}
	}
	status := response.StatusCode
	pid, _ := strconv.Atoi(response.Header.Get(config.LocalPIDHeader))
	response.Body.Close()
	if status == http.StatusNoContent && pid > 1 {
		return clientEndpoint{bonafile: true, occupied: true, pid: pid}
	}
	if status != http.StatusNotFound {
		return clientEndpoint{occupied: true}
	}

	// Older installed Bonafile binaries have the project registry endpoint
	// but lack the lightweight health route.
	request, err = http.NewRequestWithContext(probe, http.MethodGet, address+"/api/getLocalProjects", nil)
	if err != nil {
		return clientEndpoint{occupied: true}
	}
	response, err = client.Do(request)
	if err != nil {
		return clientEndpoint{occupied: true}
	}
	defer response.Body.Close()
	var legacy struct{ Projects []string }
	if response.StatusCode == http.StatusOK &&
		json.NewDecoder(io.LimitReader(response.Body, 256<<10)).Decode(&legacy) == nil &&
		legacy.Projects != nil {
		return clientEndpoint{bonafile: true, occupied: true}
	}
	return clientEndpoint{occupied: true}
}

func (c *Controller) waitForClient(ctx context.Context, pid int) error {
	ctx, cancel := context.WithTimeout(ctx, clientStartupTimeout)
	defer cancel()
	ticker := time.NewTicker(clientStartupPoll)
	defer ticker.Stop()
	for {
		if state := c.probeClient(ctx); state.bonafile && state.pid == pid {
			return nil
		}
		if currentPID, running, err := c.process.Status(Service); err != nil {
			return err
		} else if !running || currentPID != pid {
			return fmt.Errorf("Bonafile exited before its API was ready at %s", c.options.ListenAddress)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("Bonafile API did not become ready at %s: %w", c.options.ListenAddress, ctx.Err())
		case <-ticker.C:
		}
	}
}

func portInUse(address string) error {
	return fmt.Errorf("port at %s is already in use or its HTTP service did not respond", address)
}
