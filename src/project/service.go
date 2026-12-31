// Package project manages local checkouts and saved changes.
package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/ipelmar/bonafile/src/patch"
	"github.com/ipelmar/bonafile/src/storage"
)

type Storage interface {
	patch.Store
	AddDirectory(context.Context, string) (string, error)
}

type Service struct {
	store       privateStore
	dir         string
	locks       [64]sync.Mutex
	manifests   patch.ManifestCache
	browseCache browseTreeCache
}

const (
	Outdated  = 351
	Updated   = 352
	Untracked = 353
	Current   = 354
	Saved     = 355
	NoChanges = 356
)

var ErrUnsaved = errors.New("unsaved changes")

func New(dir string, store Storage) (*Service, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0700); err != nil {
		return nil, err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	return &Service{dir: abs, store: privateStore{store}}, nil
}

func (s *Service) Create(ctx context.Context, name, workspace string) (string, error) {
	dir, unlock, err := s.lockProject(name)
	if err != nil {
		return "", err
	}
	defer unlock()

	workspacePath := workspace
	workspace, err = s.resolveWorkspace(workspace)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("project folder %q does not exist; enter the path to an existing folder", workspacePath)
	}
	if err != nil {
		return "", err
	}

	state, err := s.checkoutState(dir)
	var stale *missingCheckout
	replaceLocator := errors.As(err, &stale)
	if err != nil && !replaceLocator {
		return "", err
	}
	if !replaceLocator {
		if d, err := readDetails(state); err == nil {
			if d.Path == workspace && len(d.Changes) == 1 {
				if storage.HasBackendSelection(ctx) && storage.BackendForCID(d.Changes[0]) != storage.SelectedBackend(ctx) {
					return "", errors.New("this checkout already uses a different storage backend")
				}
				return d.Changes[0], nil
			}
			return "", errors.New("project is already registered locally")
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	if _, err := os.Lstat(filepath.Join(workspace, ".patches")); err == nil {
		return "", errors.New("this folder already contains a Bonafile checkout; choose a different folder")
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return "", err
	}
	defer root.Close()
	local, err := patch.Scan(ctx, root)
	if err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(s.dir, ".create-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	patchDir := filepath.Join(stage, "patch-base")
	if err := os.Mkdir(patchDir, 0700); err != nil {
		return "", err
	}
	if err := s.newHistory(ctx, s.store).Create(ctx, patchDir, root, patch.Empty(), local); err != nil {
		return "", err
	}
	cid, err := s.publishPatch(ctx, patchDir, name, nil)
	if err != nil {
		return "", err
	}
	d := details{Name: name, Path: workspace, Changes: []string{cid}, Hidden: []string{}}
	return cid, s.registerCheckout(dir, d, replaceLocator)
}
