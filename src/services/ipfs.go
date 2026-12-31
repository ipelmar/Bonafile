package services

import (
	"context"
	"errors"
	"fmt"
	"github.com/ipelmar/bonafile/src/storage"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	ipfsReadinessPollInterval  = 250 * time.Millisecond
	ipfsProcessExitGracePeriod = 3 * time.Second
	kuboMigrationMinimumMinor  = 37
	kuboProvideStrategyMinor   = 38
	kuboProvideStrategyKey     = "Provide.Strategy"
	kuboLegacyStrategyKey      = "Reprovider.Strategy"
	kuboPinnedProvideStrategy  = "pinned"
	kuboProvideSectionKey      = "Provide"
	kuboProvideObjectJSON      = `{"Strategy":"pinned"}`
)

func (c *Controller) ensureIPFS(ctx context.Context) error {
	ctx, _ = storage.WithBackend(ctx, storage.IPFS)
	if err := c.storage.Ready(ctx); err == nil {
		_, managed, statusErr := c.process.Status("ipfs")
		if statusErr != nil {
			return statusErr
		}
		binary, err := c.ipfsBinary()
		if err != nil {
			return err
		}
		strategyKey, err := ipfsProvideStrategyKey(ctx, binary)
		if err != nil {
			return fmt.Errorf("read Kubo version: %w", err)
		}
		current, err := ipfsConfigValue(ctx, binary, strategyKey)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "repo needs migration") && managed {
				if _, err := c.process.Stop("ipfs"); err != nil {
					return err
				}
				if err := migrateIPFSRepo(ctx, binary); err != nil {
					return err
				}
				if err := setIPFSProvideStrategy(ctx, binary, strategyKey); err != nil {
					return fmt.Errorf("configure Kubo to announce pinned content only: %w", err)
				}
				if _, err := c.process.Start("ipfs", binary, []string{"daemon"}); err != nil {
					return err
				}
				return c.waitForIPFS(ctx)
			}
			return fmt.Errorf("read Kubo %s: %w", strategyKey, err)
		}
		if strings.TrimSpace(current) == kuboPinnedProvideStrategy {
			return nil
		}
		if !managed {
			return fmt.Errorf("Kubo is running outside Bonafile; run `./scripts/configure-ipfs.sh` to set %s and restart it before changing project seeding", strategyKey)
		}
		if err := setIPFSProvideStrategy(ctx, binary, strategyKey); err != nil {
			return fmt.Errorf("configure Kubo to announce pinned content only: %w", err)
		}
		if _, err := c.process.Stop("ipfs"); err != nil {
			return err
		}
		if _, err := c.process.Start("ipfs", binary, []string{"daemon"}); err != nil {
			return err
		}
		return c.waitForIPFS(ctx)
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
	if err := migrateIPFSRepo(ctx, binary); err != nil {
		return err
	}
	strategyKey, err := ipfsProvideStrategyKey(ctx, binary)
	if err != nil {
		return fmt.Errorf("read Kubo version: %w", err)
	}
	if err := setIPFSProvideStrategy(ctx, binary, strategyKey); err != nil {
		return fmt.Errorf("configure Kubo to announce pinned content only: %w", err)
	}
	if _, err := c.process.Start("ipfs", binary, []string{"daemon"}); err != nil {
		return err
	}
	return c.waitForIPFS(ctx)
}

func (c *Controller) waitForIPFS(ctx context.Context) error {
	ticker := time.NewTicker(ipfsReadinessPollInterval)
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
			} else if time.Since(processExitSeen) >= ipfsProcessExitGracePeriod {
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

func ipfsConfigValue(ctx context.Context, binary, key string) (string, error) {
	command := exec.CommandContext(ctx, binary, "config", key)
	output, err := command.CombinedOutput()
	if err != nil {
		var exitErr *exec.ExitError
		message := strings.ToLower(string(output))
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 &&
			(strings.Contains(message, "not found") || strings.Contains(message, "no such key")) {
			// Kubo exits with status 1 when the key is not present in the repo
			// config. Treat that as the default so Bonafile can set it below.
			return "", nil
		}
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
}

func migrateIPFSRepo(ctx context.Context, binary string) error {
	major, minor, err := ipfsVersionParts(ctx, binary)
	if err != nil {
		return err
	}
	if major == 0 && minor < kuboMigrationMinimumMinor {
		return nil
	}
	command := exec.CommandContext(ctx, binary, "repo", "migrate")
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("migrate Kubo repository: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func ipfsProvideStrategyKey(ctx context.Context, binary string) (string, error) {
	major, minor, err := ipfsVersionParts(ctx, binary)
	if err != nil {
		return "", err
	}
	if major > 0 || minor >= kuboProvideStrategyMinor {
		return kuboProvideStrategyKey, nil
	}
	return kuboLegacyStrategyKey, nil
}

func ipfsVersionParts(ctx context.Context, binary string) (int, int, error) {
	command := exec.CommandContext(ctx, binary, "version", "--number")
	output, err := command.Output()
	if err != nil {
		return 0, 0, fmt.Errorf("run `ipfs version --number`: %w", err)
	}
	parts := strings.Split(strings.TrimSpace(string(output)), ".")
	if len(parts) < 2 {
		return 0, 0, fmt.Errorf("unexpected Kubo version %q", strings.TrimSpace(string(output)))
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, fmt.Errorf("unexpected Kubo version %q", strings.TrimSpace(string(output)))
	}
	minorText := strings.TrimLeftFunc(parts[1], func(r rune) bool { return r < '0' || r > '9' })
	minor, err := strconv.Atoi(minorText)
	if err != nil {
		return 0, 0, fmt.Errorf("unexpected Kubo version %q", strings.TrimSpace(string(output)))
	}
	return major, minor, nil
}

func setIPFSConfig(ctx context.Context, binary, key, value string) error {
	command := exec.CommandContext(ctx, binary, "config", key, value)
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("ipfs config %s: %w: %s", key, err, strings.TrimSpace(string(output)))
	}
	return nil
}

func setIPFSProvideStrategy(ctx context.Context, binary, key string) error {
	if err := setIPFSConfig(ctx, binary, key, kuboPinnedProvideStrategy); err == nil {
		return nil
	} else if key != kuboProvideStrategyKey || !strings.Contains(strings.ToLower(err.Error()), "provide not found") {
		return err
	}
	command := exec.CommandContext(ctx, binary, "config", "--json", kuboProvideSectionKey, kuboProvideObjectJSON)
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("create Kubo Provide config: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func (c *Controller) stopIPFSIfUnused(ctx context.Context) error {
	if _, running, err := c.process.Status(Service); err != nil {
		return err
	} else if running {
		return nil
	}
	selection, err := loadSelections(c.selections)
	if err != nil {
		return err
	}
	if seedingEnabled(selection) {
		return nil
	}
	cid, err := c.site.CurrentCID()
	if err != nil {
		return err
	}
	if cid != "" {
		_, pinned, err := c.site.Status(ctx)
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
	managedBinary := ""
	if kuboDirectory := os.Getenv("BONAFILE_KUBO_DIR"); kuboDirectory != "" {
		managedBinary = filepath.Join(kuboDirectory, "ipfs")
	} else {
		dataHome := os.Getenv("XDG_DATA_HOME")
		if dataHome == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			dataHome = filepath.Join(home, ".local", "share")
		}
		managedBinary = filepath.Join(dataHome, "bonafile", "kubo", "ipfs")
	}
	if info, err := os.Stat(managedBinary); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
		return managedBinary, nil
	}
	if binary, err := exec.LookPath("ipfs"); err == nil {
		return binary, nil
	}
	return "", errors.New("ipfs not found")
}
