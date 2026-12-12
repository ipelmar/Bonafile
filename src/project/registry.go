package project

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

type checkoutLocation struct {
	Path string `json:"path"`
}

var ErrMissingCheckout = errors.New("registered checkout no longer exists")

type missingCheckout struct{ path string }

func (e *missingCheckout) Error() string {
	return fmt.Sprintf("registered checkout %q no longer exists", e.path)
}

func (e *missingCheckout) Unwrap() error { return ErrMissingCheckout }

func (s *Service) checkoutState(dir string) (string, error) {
	location, err := os.ReadFile(filepath.Join(dir, "checkout.json"))
	if err == nil {
		var checkout checkoutLocation
		if err := json.Unmarshal(location, &checkout); err != nil {
			return "", err
		}
		workspace, err := s.resolveWorkspace(checkout.Path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				if _, statErr := os.Lstat(checkout.Path); errors.Is(statErr, fs.ErrNotExist) {
					return "", &missingCheckout{path: checkout.Path}
				}
			}
			return "", fmt.Errorf("locate checkout %q: %w", checkout.Path, err)
		}
		state := filepath.Join(workspace, ".patches")
		if info, err := os.Lstat(state); err != nil {
			return "", err
		} else if !info.IsDir() {
			return "", fmt.Errorf("invalid checkout metadata directory %q", state)
		}
		branchState := filepath.Join(state, "branches", filepath.Base(dir))
		if info, err := os.Lstat(branchState); err == nil && info.IsDir() {
			return branchState, nil
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		return state, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	d, err := readDetails(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return dir, nil
	}
	if err != nil {
		return "", err
	}
	return s.migrateCheckout(dir, d)
}

// AttachCheckout links a checkout found in a working directory into this
// deployment's project registry. The checkout's .patches directory remains
// the source of its branch and working state.
func (s *Service) AttachCheckout(name, workspace string) error {
	dir, unlock, err := s.lockProject(name)
	if err != nil {
		return err
	}
	defer unlock()

	workspace, err = s.resolveWorkspace(workspace)
	if err != nil {
		return err
	}
	patches := filepath.Join(workspace, ".patches")
	if info, err := os.Stat(patches); err != nil {
		return fmt.Errorf("locate current checkout metadata: %w", err)
	} else if !info.IsDir() {
		return fmt.Errorf("checkout metadata %q is not a directory", patches)
	}

	state := filepath.Join(patches, "branches", name)
	if info, statErr := os.Stat(state); errors.Is(statErr, fs.ErrNotExist) {
		state = patches
	} else if statErr != nil {
		return statErr
	} else if !info.IsDir() {
		return fmt.Errorf("branch metadata %q is not a directory", state)
	}
	details, err := readDetails(state)
	if err != nil {
		return fmt.Errorf("read checkout metadata for %q: %w", name, err)
	}
	if details.Name != name {
		return fmt.Errorf("checkout metadata names %q, not %q", details.Name, name)
	}
	if details.Path != "" {
		metadataWorkspace, err := s.resolveWorkspace(details.Path)
		if err != nil {
			return err
		}
		if metadataWorkspace != workspace {
			return fmt.Errorf("checkout metadata points to %q, not %q", metadataWorkspace, workspace)
		}
	}

	locatorPath := filepath.Join(dir, "checkout.json")
	data, err := os.ReadFile(locatorPath)
	if err == nil {
		var locator checkoutLocation
		if err := json.Unmarshal(data, &locator); err != nil {
			return fmt.Errorf("decode checkout locator: %w", err)
		}
		registered, err := s.resolveWorkspace(locator.Path)
		if err != nil {
			return err
		}
		if registered != workspace {
			return fmt.Errorf("project %q is already linked to %q", name, registered)
		}
		return nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return writeStateFile(dir, "checkout.json", checkoutLocation{Path: workspace})
}

func (s *Service) register(dir string, d details) error {
	return s.registerCheckout(dir, d, false)
}

func (s *Service) registerCheckout(dir string, d details, replaceLocator bool) error {
	state := filepath.Join(d.Path, ".patches")
	if err := os.Mkdir(state, 0700); err != nil {
		return fmt.Errorf("create checkout metadata: %w", err)
	}
	registered := false
	defer func() {
		if !registered {
			_ = os.RemoveAll(state)
		}
	}()
	branchState := filepath.Join(state, "branches", d.Name)
	if err := os.MkdirAll(filepath.Join(branchState, "changes"), 0700); err != nil {
		return err
	}
	if err := writeDetails(branchState, d); err != nil {
		return err
	}
	if err := writeStateFile(state, "HEAD.json", map[string]string{"branch": d.Name}); err != nil {
		return err
	}
	if replaceLocator {
		if err := writeStateFile(dir, "checkout.json", checkoutLocation{Path: d.Path}); err != nil {
			return err
		}
		registered = true
		return nil
	}
	stage, err := os.MkdirTemp(s.dir, ".register-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := writeStateFile(stage, "checkout.json", checkoutLocation{Path: d.Path}); err != nil {
		return err
	}
	if err := os.Rename(stage, dir); err != nil {
		return err
	}
	registered = true
	return nil
}

func (s *Service) registerBranchState(workspace, name string, d details) (string, error) {
	root := filepath.Join(workspace, ".patches")
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	branchDir := filepath.Join(root, "branches", name)
	createdState := false
	if _, err := os.Lstat(branchDir); err == nil {
		if !infoIsDir(branchDir) {
			return "", fmt.Errorf("invalid branch state directory %q", branchDir)
		}
		if existing, readErr := readDetails(branchDir); errors.Is(readErr, fs.ErrNotExist) {
			if err := os.MkdirAll(filepath.Join(branchDir, "changes"), 0700); err != nil {
				return "", err
			}
			if err := writeDetails(branchDir, d); err != nil {
				return "", err
			}
			createdState = true
		} else if readErr != nil {
			return "", readErr
		} else if existing.Name != name || existing.Path != workspace {
			return "", fmt.Errorf("branch %q already belongs to another local checkout", name)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	} else {
		createdState = true
		if err := os.MkdirAll(filepath.Join(branchDir, "changes"), 0700); err != nil {
			return "", err
		}
		if err := writeDetails(branchDir, d); err != nil {
			_ = os.RemoveAll(branchDir)
			return "", err
		}
	}
	locator := filepath.Join(s.dir, name)
	if err := os.MkdirAll(locator, 0700); err != nil {
		if createdState {
			_ = os.RemoveAll(branchDir)
		}
		return "", err
	}
	if err := writeStateFile(locator, "checkout.json", checkoutLocation{Path: workspace}); err != nil {
		if createdState {
			_ = os.RemoveAll(branchDir)
		}
		return "", err
	}
	return branchDir, nil
}

func infoIsDir(name string) bool {
	info, err := os.Lstat(name)
	return err == nil && info.IsDir()
}

func (s *Service) migrateCheckout(dir string, d details) (string, error) {
	workspace, err := s.resolveWorkspace(d.Path)
	if err != nil {
		return "", err
	}
	state := filepath.Join(workspace, ".patches")
	if _, err := os.Lstat(state); err == nil {
		return "", fmt.Errorf("cannot migrate %q because .patches already exists", d.Name)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}

	stage, err := os.MkdirTemp(workspace, ".patches-migrate-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	copy := filepath.Join(stage, "state")
	if err := copyTree(context.Background(), dir, copy); err != nil {
		return "", err
	}
	if err := os.Rename(copy, state); err != nil {
		return "", err
	}
	if err := writeStateFile(dir, "checkout.json", checkoutLocation{Path: workspace}); err != nil {
		_ = os.RemoveAll(state)
		return "", err
	}

	// The checkout becomes authoritative only after the locator is durable.
	_ = os.RemoveAll(filepath.Join(dir, "changes"))
	_ = os.Remove(filepath.Join(dir, "project_details.json"))
	return state, nil
}
