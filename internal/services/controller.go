// Package services coordinates the two user-facing background services.
package services

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ipelmar/bonafile/internal/daemon"
	"github.com/ipelmar/bonafile/internal/site"
)

const (
	Client = "client"
	Webapp = "webapp"
)

type Storage interface {
	site.Storage
	Ready(context.Context) error
}

type Options struct {
	Endpoint      string
	ListenAddress string
	Projects      string
	WebDirectory  string
	WebOrigins    []string
	Timeout       time.Duration
}

type Status struct {
	Name    string
	Running bool
	Details string
}

type Controller struct {
	options Options
	storage Storage
	process *daemon.Manager
	site    *site.Service
	root    string
}

func New(options Options, storage Storage) (*Controller, error) {
	if storage == nil {
		return nil, errors.New("IPFS storage is required")
	}
	if options.Timeout <= 0 {
		options.Timeout = 5 * time.Minute
	}
	process, err := daemon.New()
	if err != nil {
		return nil, err
	}
	siteService, err := site.New(storage)
	if err != nil {
		return nil, err
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return &Controller{
		options: options,
		storage: storage,
		process: process,
		site:    siteService,
		root:    findRepositoryRoot(workingDirectory, options.WebDirectory),
	}, nil
}

func (c *Controller) Status(ctx context.Context) []Status {
	clientPID, clientProcess, _ := c.process.Status("client")
	readyContext, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	ipfsReady := c.storage.Ready(readyContext) == nil
	cancel()

	client := Status{Name: Client}
	if clientProcess {
		client.Running = true
		if ipfsReady {
			client.Details = fmt.Sprintf("serving projects · PID %d", clientPID)
		} else {
			client.Details = fmt.Sprintf("running, but IPFS is unavailable · PID %d", clientPID)
		}
	} else if ipfsReady {
		client.Details = "stopped · local project service is off"
	} else {
		client.Details = "stopped · IPFS is off"
	}

	webContext, webCancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	cid, pinned, pinErr := c.site.Status(webContext)
	webCancel()
	webapp := Status{Name: Webapp}
	switch {
	case pinErr == nil && cid != "" && pinned && ipfsReady:
		webapp.Running = true
		webapp.Details = fmt.Sprintf("serving https://%s.ipfs.dweb.link", cid)
	case pinErr == nil && cid != "" && pinned:
		webapp.Details = fmt.Sprintf("pinned, but IPFS is offline · %s", cid)
	case pinErr == nil && cid != "":
		webapp.Details = fmt.Sprintf("stopped · %s", cid)
	case cid != "":
		webapp.Details = fmt.Sprintf("IPFS is unavailable · %s", cid)
	case pinErr == nil:
		webapp.Details = "stopped · web app has not been published"
	default:
		webapp.Details = "stopped · IPFS is unavailable"
	}
	return []Status{client, webapp}
}

func (c *Controller) Toggle(ctx context.Context, name string, enable bool) (string, error) {
	switch name {
	case Client:
		return c.setClient(ctx, enable)
	case Webapp:
		return c.setWebapp(ctx, enable)
	default:
		return "", fmt.Errorf("unknown service %q", name)
	}
}

func (c *Controller) setClient(ctx context.Context, enable bool) (string, error) {
	if enable {
		webDirectory, err := c.prepareWebDirectory(ctx)
		if err != nil {
			return "", err
		}
		if err := c.ensureIPFS(ctx); err != nil {
			return "", err
		}
		if _, running, err := c.process.Status("client"); err != nil {
			return "", err
		} else if running {
			return "Client is already running.", nil
		}
		executable, err := os.Executable()
		if err != nil {
			return "", err
		}
		arguments := []string{
			"--ipfs-api", c.options.Endpoint,
			"--listen", c.options.ListenAddress,
			"--projects", c.options.Projects,
			"--timeout", c.options.Timeout.String(),
			"--web", webDirectory,
			"--web-origins", strings.Join(c.options.WebOrigins, ","),
			"run-client",
		}
		pid, err := c.process.Start("client", executable, arguments)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Client is running in the background (PID %d). Log: %s", pid, c.process.LogPath("client")), nil
	}
	stopped, err := c.process.Stop("client")
	if err != nil {
		return "", err
	}
	if !stopped {
		if _, running, _ := c.process.Status("client"); !running {
			return "Client is already stopped.", nil
		}
	}
	if err := c.stopIPFSIfUnused(ctx); err != nil {
		return "", err
	}
	return "Client stopped.", nil
}

func (c *Controller) setWebapp(ctx context.Context, enable bool) (string, error) {
	if enable {
		if err := c.ensureIPFS(ctx); err != nil {
			return "", err
		}
		webDirectory, err := c.prepareWebDirectory(ctx)
		if err != nil {
			return "", err
		}
		cid, err := c.site.Publish(ctx, webDirectory)
		if err != nil {
			return "", err
		}
		gateway := "https://" + cid + ".ipfs.dweb.link/"
		origin := strings.TrimSuffix(gateway, "/")
		return fmt.Sprintf("Webapp is published and pinned.\nCID: %s\nURL: %s\nFor local file features, allow this origin when starting the Client: bonafile --web-origins %q services\nKubo log: %s", cid, gateway, origin, c.process.LogPath("ipfs")), nil
	}
	if cid, err := c.site.CurrentCID(); err != nil {
		return "", err
	} else if cid != "" {
		if _, err := c.site.Support(ctx, false); err != nil {
			return "", err
		}
	}
	if err := c.stopIPFSIfUnused(ctx); err != nil {
		return "", err
	}
	return "Webapp support stopped. Its content is unpinned from this node.", nil
}

func (c *Controller) ensureIPFS(ctx context.Context) error {
	if err := c.storage.Ready(ctx); err == nil {
		return nil
	}
	if !loopbackEndpoint(c.options.Endpoint) {
		return errors.New("the configured IPFS API is unavailable and is not local, so the CLI cannot start it")
	}
	if _, running, err := c.process.Status("ipfs"); err != nil {
		return err
	} else if running {
		return fmt.Errorf("Kubo is starting; check %s", c.process.LogPath("ipfs"))
	}
	binary, err := c.ipfsBinary()
	if err != nil {
		return errors.New("Kubo is not available; install it or set BONAFILE_IPFS_API to a running node")
	}
	ipfsPath := os.Getenv("IPFS_PATH")
	if ipfsPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		ipfsPath = filepath.Join(home, ".ipfs")
	}
	if _, err := os.Stat(filepath.Join(ipfsPath, "config")); errors.Is(err, os.ErrNotExist) {
		initialize := exec.CommandContext(ctx, binary, "init")
		initialize.Stdout, initialize.Stderr = os.Stdout, os.Stderr
		if err := initialize.Run(); err != nil {
			return fmt.Errorf("initialize Kubo: %w", err)
		}
	} else if err != nil {
		return err
	}
	if _, err := c.process.Start("ipfs", binary, []string{"daemon"}); err != nil {
		return err
	}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	var processExitSeen time.Time
	var readinessError error
	for {
		if err := c.storage.Ready(ctx); err == nil {
			return nil
		} else {
			readinessError = err
		}
		if _, running, err := c.process.Status("ipfs"); err != nil {
			return err
		} else if !running {
			// Kubo may be managed by another tool, or its process may outlive the
			// PID marker check. Give its RPC API a short grace period before
			// treating startup as a failure (notably when the repo lock is held).
			if processExitSeen.IsZero() {
				processExitSeen = time.Now()
			} else if time.Since(processExitSeen) >= 3*time.Second {
				return fmt.Errorf("Kubo did not become available at %s: %v; see %s", c.options.Endpoint, readinessError, c.process.LogPath("ipfs"))
			}
		} else {
			processExitSeen = time.Time{}
		}
		select {
		case <-ctx.Done():
			_, _ = c.process.Stop("ipfs")
			return fmt.Errorf("waiting for Kubo: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}

func (c *Controller) stopIPFSIfUnused(ctx context.Context) error {
	if _, running, err := c.process.Status("client"); err != nil {
		return err
	} else if running {
		return nil
	}
	cid, err := c.site.CurrentCID()
	if err != nil {
		return err
	}
	if cid != "" {
		pinned, err := c.storage.IsPinned(ctx, cid)
		if err != nil {
			return fmt.Errorf("could not confirm the web app pin; leaving Kubo running: %w", err)
		}
		if pinned {
			return nil
		}
	}
	_, managed, err := c.process.Status("ipfs")
	if err != nil || !managed {
		return err
	}
	_, err = c.process.Stop("ipfs")
	return err
}

func (c *Controller) ipfsBinary() (string, error) {
	if binary, err := exec.LookPath("ipfs"); err == nil {
		return binary, nil
	}
	if c.root != "" {
		binary := filepath.Join(c.root, "internal", "tools", "bin", "ipfs")
		if info, err := os.Stat(binary); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
			return binary, nil
		}
	}
	return "", errors.New("ipfs not found")
}

func (c *Controller) prepareWebDirectory(ctx context.Context) (string, error) {
	directory := c.webDirectory()
	if c.root == "" {
		if _, err := os.Stat(filepath.Join(directory, "index.html")); err != nil {
			return "", errors.New("web app source is unavailable; run this from the Bonafile repository or pass --web with a built React directory")
		}
		return directory, nil
	}
	webSource := filepath.Join(c.root, "internal", "webapp")
	if err := c.installWebDependencies(ctx, webSource); err != nil {
		return "", err
	}
	environment, err := c.webBuildEnvironment(ctx, directory)
	if err != nil {
		return "", err
	}
	build := exec.CommandContext(ctx, "npm", "--prefix", webSource, "run", "build")
	build.Dir, build.Env = c.root, environment
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return "", fmt.Errorf("build web app: %w", err)
	}
	if _, err := os.Stat(filepath.Join(directory, "index.html")); err != nil {
		return "", fmt.Errorf("web app build did not create %s/index.html: %w", directory, err)
	}
	return directory, nil
}

func (c *Controller) installWebDependencies(ctx context.Context, webSource string) error {
	lockPath := filepath.Join(webSource, "package-lock.json")
	installedLock := filepath.Join(webSource, "node_modules", ".bonafile-package-lock")
	_, reactScriptsErr := os.Stat(filepath.Join(webSource, "node_modules", ".bin", "react-scripts"))
	lock, lockErr := os.ReadFile(lockPath)
	installed, installedErr := os.ReadFile(installedLock)
	if reactScriptsErr == nil && lockErr == nil && installedErr == nil && string(lock) == string(installed) {
		return nil
	}
	install := exec.CommandContext(ctx, "npm", "--prefix", webSource, "ci", "--no-audit", "--no-fund")
	install.Dir = c.root
	install.Stdout, install.Stderr = os.Stdout, os.Stderr
	if err := install.Run(); err != nil {
		return fmt.Errorf("install web app dependencies: %w", err)
	}
	if err := os.WriteFile(installedLock, lock, 0600); err != nil {
		return fmt.Errorf("record installed web app dependencies: %w", err)
	}
	return nil
}

func (c *Controller) webBuildEnvironment(ctx context.Context, directory string) ([]string, error) {
	values := map[string]string{"BUILD_PATH": directory}
	manifest := os.Getenv("BONAFILE_CONTRACT_DEPLOYMENT")
	if manifest == "" {
		manifest = os.Getenv("DECOMMIT_CONTRACT_DEPLOYMENT")
	}
	if manifest != "" {
		configScript := filepath.Join(c.root, "internal", "contracts", "scripts", "client-config.js")
		for key, field := range map[string]string{
			"REACT_APP_CONTRACT_ADDRESS":  "address",
			"REACT_APP_CONTRACT_ABI":      "abi",
			"REACT_APP_CONTRACT_CHAIN_ID": "chain",
		} {
			command := exec.CommandContext(ctx, "node", configScript, manifest, field)
			command.Dir = c.root
			output, err := command.Output()
			if err != nil {
				return nil, fmt.Errorf("read contract deployment setting %s: %w", field, err)
			}
			values[key] = strings.TrimSpace(string(output))
		}
	}
	environment := os.Environ()
	for key, value := range values {
		environment = setEnvironment(environment, key, value)
	}
	return environment, nil
}

func (c *Controller) webDirectory() string {
	directory := c.options.WebDirectory
	if filepath.IsAbs(directory) {
		return directory
	}
	if c.root != "" {
		return filepath.Join(c.root, directory)
	}
	workingDirectory, _ := os.Getwd()
	return filepath.Join(workingDirectory, directory)
}

func findRepositoryRoot(workingDirectory, webDirectory string) string {
	candidates := []string{workingDirectory}
	if filepath.IsAbs(webDirectory) {
		candidates = append(candidates, webDirectory)
	}
	for _, candidate := range candidates {
		for directory := candidate; ; directory = filepath.Dir(directory) {
			if fileExists(filepath.Join(directory, "cmd", "bonafile", "main.go")) &&
				fileExists(filepath.Join(directory, "internal", "webapp", "package.json")) {
				return directory
			}
			parent := filepath.Dir(directory)
			if parent == directory {
				break
			}
		}
	}
	return ""
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func setEnvironment(environment []string, key, value string) []string {
	prefix := key + "="
	result := make([]string, 0, len(environment)+1)
	for _, entry := range environment {
		if !strings.HasPrefix(entry, prefix) {
			result = append(result, entry)
		}
	}
	return append(result, prefix+value)
}

func loopbackEndpoint(endpoint string) bool {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}
