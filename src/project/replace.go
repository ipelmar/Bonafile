package project

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/ipelmar/bonafile/src/patch"
)

type replacementOptions struct {
	abortBackup  string
	switchBranch bool
	recoveryDir  string
	historyBase  *patch.Tree
}

// Keep the workspace and all unchanged directories in place. In particular,
// a shell or file watcher can hold a reference to their original inodes.
func (s *Service) replaceCheckout(ctx context.Context, dir string, d details, h *patch.History, local, target patch.Tree, options replacementOptions) (result error) {
	workspace, err := s.resolveWorkspace(d.Path)
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(workspace), ".bonafile-update-")
	if err != nil {
		return err
	}
	var undo []func() error
	defer func() {
		if result != nil {
			var failures error
			for _, reverse := range slices.Backward(undo) {
				failures = errors.Join(failures, reverse())
			}
			if failures != nil {
				result = errors.Join(result, fmt.Errorf("rollback incomplete; recover saved files from %s: %w", stage, failures))
				return
			}
		}
		os.RemoveAll(stage)
	}()
	next := filepath.Join(stage, "next")
	backup := filepath.Join(stage, "previous")
	for _, path := range []string{next, backup} {
		if err := os.Mkdir(path, 0700); err != nil {
			return err
		}
	}
	paths := patch.Changed(local, target)
	var folders, files []string
	for _, name := range paths {
		if err := protectPath(name); err != nil {
			return err
		}
		if _, ok := target.Folders[name]; ok {
			folders = append(folders, name)
		}
		if hasFile(target, name) {
			files = append(files, name)
		}
	}
	var source *checkoutSource
	if options.historyBase != nil {
		root, err := os.OpenRoot(workspace)
		if err != nil {
			return err
		}
		defer root.Close()
		source = &checkoutSource{root, *options.historyBase, local}
	}
	if err := materializeUpdates(ctx, next, h, target, folders, files, source); err != nil {
		return err
	}
	if err := writeDetails(stage, d); err != nil {
		return err
	}
	if options.switchBranch {
		if err := writeStateFile(stage, "HEAD.json", map[string]string{"branch": d.Name}); err != nil {
			return err
		}
	}
	current, err := s.workingTree(ctx, workspace, local)
	if err != nil {
		return err
	}
	if !patch.Equal(current, local) {
		return errors.New("workspace changed during update, retry after saving your edits")
	}
	move := func(from, to string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := os.Lstat(to); err == nil {
			return fmt.Errorf("%s appeared during update; retry", to)
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := os.Rename(from, to); err != nil {
			return err
		}
		undo = append(undo, func() error {
			if _, err := os.Lstat(from); err == nil {
				return fmt.Errorf("cannot roll back over newly created %s", from)
			} else if !os.IsNotExist(err) {
				return err
			}
			return os.Rename(to, from)
		})
		return nil
	}
	// Children leave before their parent. Never recursively delete a working
	// directory: untracked metadata or a newly created file must stop the swap.
	for _, name := range slices.Backward(paths) {
		path := filepath.Join(workspace, name)
		if hasFile(local, name) {
			saved := filepath.Join(backup, name)
			if err := os.MkdirAll(filepath.Dir(saved), 0700); err != nil {
				return err
			}
			if err := move(path, saved); err != nil {
				return err
			}
		} else if _, ok := local.Folders[name]; ok {
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			if err := os.Remove(path); err != nil {
				return err
			}
			undo = append(undo, func() error { return os.Mkdir(path, info.Mode().Perm()) })
		}
	}
	for _, name := range folders {
		path := filepath.Join(workspace, name)
		if err := os.Mkdir(path, 0755); err != nil {
			return err
		}
		undo = append(undo, func() error { return os.Remove(path) })
	}
	for _, name := range files {
		if hasFile(local, name) {
			info, err := os.Stat(filepath.Join(backup, name))
			if err != nil {
				return err
			}
			if err := os.Chmod(filepath.Join(next, name), info.Mode().Perm()); err != nil {
				return err
			}
		}
		if err := move(filepath.Join(next, name), filepath.Join(workspace, name)); err != nil {
			return err
		}
	}
	// Restore leaves the index, branch and history unchanged. Keep displaced
	// files only after all worktree changes have succeeded.
	if options.recoveryDir != "" {
		if err := ctx.Err(); err != nil {
			return err
		}
		return os.Rename(backup, filepath.Join(options.recoveryDir, "files"))
	}
	replaceState := func(directory, file string) error {
		dest := filepath.Join(directory, file)
		if err := ctx.Err(); err != nil {
			return err
		}
		saved := filepath.Join(stage, "old-"+file)
		if err := os.Link(dest, saved); err != nil {
			return err
		}
		if err := os.Rename(filepath.Join(stage, file), dest); err != nil {
			return err
		}
		undo = append(undo, func() error { return os.Rename(saved, dest) })
		return nil
	}
	if err := replaceState(dir, "project_details.json"); err != nil {
		return err
	}
	if options.abortBackup != "" {
		return os.Rename(backup, filepath.Join(options.abortBackup, "files"))
	}
	if options.switchBranch {
		return replaceState(filepath.Join(workspace, ".patches"), "HEAD.json")
	}
	return nil
}
