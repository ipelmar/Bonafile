package project

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ipelmar/bonafile/src/patch"
)

func resolveDirectory(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", errors.New("a local folder path is required")
	}
	dir, err := filepath.Abs(raw)
	if err != nil {
		return "", err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("expected a folder: %s", dir)
	}
	return dir, nil
}

func (s *Service) checkWorkspace(dir string) error {
	for _, pair := range [][2]string{{s.dir, dir}, {dir, s.dir}} {
		rel, err := filepath.Rel(pair[0], pair[1])
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return errors.New("workspace overlaps Bonafile's local project registry")
		}
	}
	return nil
}

func (s *Service) resolveWorkspace(raw string) (string, error) {
	dir, err := resolveDirectory(raw)
	if err != nil {
		return "", err
	}
	return dir, s.checkWorkspace(dir)
}

func (s *Service) workingTree(ctx context.Context, workspace string, tracked ...patch.Tree) (patch.Tree, error) {
	workspace, err := s.resolveWorkspace(workspace)
	if err != nil {
		return patch.Tree{}, err
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return patch.Tree{}, err
	}
	defer root.Close()
	return patch.Scan(ctx, root, tracked...)
}
