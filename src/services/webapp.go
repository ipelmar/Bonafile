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
)

func (c *Controller) prepareWebDirectory(ctx context.Context) (string, error) {
	directory := c.webDirectory()
	if c.root == "" {
		if _, err := os.Stat(filepath.Join(directory, "index.html")); err != nil {
			return "", errors.New("web app source is unavailable; run this from the Bonafile repository or pass --web with a built React directory")
		}
		return directory, nil
	}
	webSource := filepath.Join(c.root, "src", "webapp")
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
	_, viteErr := os.Stat(filepath.Join(webSource, "node_modules", ".bin", "vite"))
	lock, lockErr := os.ReadFile(lockPath)
	installed, installedErr := os.ReadFile(installedLock)
	if viteErr == nil && lockErr == nil && installedErr == nil && string(lock) == string(installed) {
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
	if manifest != "" {
		configScript := filepath.Join(c.root, "src", "contracts", "scripts", "client-config.js")
		for key, field := range map[string]string{
			"VITE_CONTRACT_ADDRESS":  "address",
			"VITE_CONTRACT_ABI":      "abi",
			"VITE_CONTRACT_CHAIN_ID": "chain",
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
				fileExists(filepath.Join(directory, "src", "webapp", "package.json")) {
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
