package project

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/ipelmar/bonafile/src/patch"
)

const (
	minConcurrentMaterializeFiles = 4
	maxConcurrentMaterializeFiles = 16
)

// CheckoutBranch switches the files in the existing workspace to a branch's
// committed tree. Per-branch indexes and local commits remain under .patches.
func (s *Service) CheckoutBranch(ctx context.Context, currentName, targetName string, changes []string) (string, error) {
	unlock, err := s.lockProjects(currentName, targetName)
	if err != nil {
		return "", err
	}
	locked := true
	defer func() {
		if locked {
			unlock()
		}
	}()

	currentDir, err := s.checkoutState(filepath.Join(s.dir, currentName))
	if err != nil {
		return "", err
	}
	current, err := readDetails(currentDir)
	if err != nil {
		return "", fmt.Errorf("download this project before checking out another branch: %w", err)
	}
	workspace, err := s.resolveWorkspace(current.Path)
	if err != nil {
		return "", err
	}
	root := filepath.Join(workspace, ".patches")
	activeName, err := checkoutBranchName(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if activeName == targetName {
		return workspace, nil
	}
	if activeName != "" && activeName != currentName {
		unlock()
		locked = false
		return s.CheckoutBranch(ctx, activeName, targetName, changes)
	}
	if currentName == targetName {
		return "", errors.New("that branch is already checked out")
	}
	if err := requireWritable(current); err != nil {
		return "", err
	}
	if err := verifyCurrentBranch(root, currentName); err != nil {
		return "", err
	}

	_, currentHead, currentIndex, err := s.stagedTrees(ctx, currentDir, current)
	if err != nil {
		return "", err
	}
	working, err := s.workingTree(ctx, workspace, currentHead, currentIndex)
	if err != nil {
		return "", err
	}
	if !patch.Equal(currentHead, currentIndex) || !patch.Equal(currentIndex, working) {
		return "", ErrUnsaved
	}

	targetLocator := filepath.Join(s.dir, targetName)
	targetDir := ""
	locatorExisted := false
	if _, statErr := os.Stat(filepath.Join(targetLocator, "checkout.json")); statErr == nil {
		locatorExisted = true
		targetDir, err = s.checkoutState(targetLocator)
		if err != nil {
			return "", err
		}
		target, readErr := readDetails(targetDir)
		if readErr == nil && target.Name == targetName {
			if target.Path != current.Path {
				return "", fmt.Errorf("branch %q already has a different local checkout at %s", targetName, target.Path)
			}
		} else if readErr == nil || errors.Is(readErr, fs.ErrNotExist) {
			targetDir = ""
		} else {
			return "", readErr
		}
	}
	created := false
	if targetDir == "" {
		// The registry can be rebuilt after a reinstall. Preserve the existing
		// branch's local commits and index even if its locator is missing.
		target := details{Name: targetName, Path: workspace, Changes: slices.Clone(changes)}
		branchDir := filepath.Join(root, "branches", targetName)
		_, statErr := os.Lstat(branchDir)
		created = errors.Is(statErr, fs.ErrNotExist)

		targetDir, err = s.registerBranchState(workspace, targetName, target)
		if err != nil {
			return "", err
		}
	}
	rollbackCreated := func() {
		if !created {
			return
		}
		_ = os.RemoveAll(targetDir)
		if locatorExisted {
			_ = writeStateFile(targetLocator, "checkout.json", checkoutLocation{Path: workspace})
		} else {
			_ = os.RemoveAll(targetLocator)
		}
	}

	target, err := readDetails(targetDir)
	if err != nil {
		rollbackCreated()
		return "", err
	}
	if target.Path != current.Path {
		rollbackCreated()
		return "", fmt.Errorf("branch %q is registered to another checkout", targetName)
	}
	if target.Rebase != nil {
		return "", errors.New("target branch has a rebase in progress")
	}
	// Drop the accepted prefix of the local queue and replay remaining
	// commits on the new base, including changes accepted while away.
	target, _, err = reconcileCommits(target, changes)
	if err != nil {
		rollbackCreated()
		return "", err
	}
	target.Changes = slices.Clone(changes)
	targetHistory, _, targetTree, err := s.stagedTrees(ctx, targetDir, target)
	if err != nil {
		rollbackCreated()
		return "", err
	}
	if err := s.replaceCheckout(ctx, targetDir, target, targetHistory, working, targetTree, replacementOptions{switchBranch: true}); err != nil {
		rollbackCreated()
		return "", err
	}
	return workspace, nil
}

func verifyCurrentBranch(root, name string) error {
	branch, err := checkoutBranchName(root)
	if errors.Is(err, fs.ErrNotExist) {
		return writeStateFile(root, "HEAD.json", map[string]string{"branch": name})
	}
	if err != nil {
		return err
	}
	if branch != "" && branch != name {
		return fmt.Errorf("local checkout is on %q, not %q; refresh the project page and retry", branch, name)
	}
	return nil
}

func checkoutBranchName(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "HEAD.json"))
	if err != nil {
		return "", err
	}
	var head struct {
		Branch string `json:"branch"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return "", err
	}
	return head.Branch, nil
}

func (s *Service) Download(ctx context.Context, name, parent string, changes []string) (int, error) {
	dir, unlock, err := s.lockProject(name)
	if err != nil {
		return 0, err
	}
	defer unlock()
	workspace, err := resolveDirectory(parent)
	if err != nil {
		return 0, err
	}
	dest := filepath.Join(workspace, name)
	if err := s.checkWorkspace(dest); err != nil {
		return 0, err
	}
	state, err := s.checkoutState(dir)
	stale := errors.Is(err, ErrMissingCheckout)
	if err != nil && !stale {
		return 0, err
	}
	if _, err := os.Lstat(dest); err == nil {
		if !stale {
			if existing, e := readDetails(state); e == nil && existing.Name == name && existing.Path == dest {
				return Current, nil
			}
		}
		return 0, fmt.Errorf("destination %q already exists; choose another parent directory or move the existing item first", dest)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	if !stale {
		if existing, err := readDetails(state); err == nil {
			return 0, fmt.Errorf("project already checked out at %q", existing.Path)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return 0, err
		}
	}
	h := s.newHistory(ctx, s.store)
	remote, err := h.Load(ctx, changes)
	if err != nil {
		return 0, err
	}
	stage, err := os.MkdirTemp(workspace, ".bonafile-clone-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(stage)
	if err := materialize(ctx, stage, h, remote, remote.Directories(), remote.Paths()); err != nil {
		return 0, err
	}
	if err := os.Rename(stage, dest); err != nil {
		return 0, err
	}
	d := details{Name: name, Path: dest, Changes: changes, Hidden: []string{}}
	if err := s.registerCheckout(dir, d, stale); err != nil {
		if rollbackErr := os.Rename(dest, stage); rollbackErr != nil {
			return 0, errors.Join(err, fmt.Errorf("checkout remains at %s: %w", dest, rollbackErr))
		}
		return 0, err
	}
	return Updated, nil
}

func protectPath(name string) error {
	for _, part := range strings.Split(name, "/") {
		if strings.EqualFold(part, ".git") || strings.EqualFold(part, ".patches") {
			return fmt.Errorf("patch attempts to write local metadata: %s", name)
		}
	}
	return nil
}

func materialize(ctx context.Context, dir string, h *patch.History, t patch.Tree, folders, files []string) error {
	return materializeUpdates(ctx, dir, h, t, folders, files, nil)
}

type checkoutSource struct {
	root        *os.Root
	base, local patch.Tree
}

func (source *checkoutSource) write(ctx context.Context, h *patch.History, name string, target patch.File, out io.Writer) error {
	if source == nil || !patch.IsText(name) || !target.HasContentHash() {
		return h.Write(ctx, name, target, out)
	}
	base, exists := source.base.Files[name]
	if !exists || source.local.Files[name].Hash != base.Hash {
		return h.Write(ctx, name, target, out)
	}
	// An unchanged local file can stand in for the entire old history.
	file, err := source.root.Open(filepath.FromSlash(name))
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil || info.Size() > maxInPlaceTextBytes {
		file.Close()
		return h.Write(ctx, name, target, out)
	}
	data := make([]byte, info.Size())
	_, readErr := io.ReadFull(file, data)
	if err := errors.Join(readErr, file.Close()); err != nil {
		return err
	}
	if !matchesTextHash(data, base.Hash) {
		return h.Write(ctx, name, target, out)
	}
	text, ok, err := h.TextAfter(ctx, name, base, target, string(data))
	if err != nil {
		return err
	}
	if !ok {
		return h.Write(ctx, name, target, out)
	}
	if !matchesTextHash([]byte(text), target.Hash) {
		return fmt.Errorf("incorrect target hash for %s", name)
	}
	_, err = io.WriteString(out, text)
	return err
}

func materializeUpdates(ctx context.Context, dir string, h *patch.History, t patch.Tree, folders, files []string, source *checkoutSource) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, name := range folders {
		if err := protectPath(name); err != nil {
			return err
		}
		if err := root.MkdirAll(filepath.FromSlash(name), 0755); err != nil {
			return err
		}
	}
	lastParent := "."
	for _, name := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := protectPath(name); err != nil {
			return err
		}
		local := filepath.FromSlash(name)
		if parent := filepath.Dir(local); parent != lastParent {
			if err := root.MkdirAll(parent, 0755); err != nil {
				return err
			}
			lastParent = parent
		}
	}
	if len(files) == 0 {
		return nil
	}
	workerCount := min(len(files), max(minConcurrentMaterializeFiles, min(runtime.GOMAXPROCS(0), maxConcurrentMaterializeFiles)))
	workContext, cancel := context.WithCancel(ctx)
	defer cancel()
	jobs := make(chan string)
	var workers sync.WaitGroup
	var firstError error
	var firstErrorOnce sync.Once
	for range workerCount {
		workers.Add(1)
		go func() {
			defer workers.Done()
			reader := h.NewReader()
			for name := range jobs {
				if workContext.Err() != nil {
					return
				}
				local := filepath.FromSlash(name)
				out, err := root.OpenFile(local, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
				if err == nil {
					writeErr := source.write(workContext, reader, name, t.Files[name], out)
					err = errors.Join(writeErr, out.Close())
				}
				if err != nil {
					firstErrorOnce.Do(func() {
						firstError = fmt.Errorf("write %s: %w", name, err)
						cancel()
					})
					return
				}
			}
		}()
	}
sendJobs:
	for _, name := range files {
		select {
		case jobs <- name:
		case <-workContext.Done():
			break sendJobs
		}
	}
	close(jobs)
	workers.Wait()
	if firstError != nil {
		return firstError
	}
	return ctx.Err()
}

func copyTree(ctx context.Context, source, target string) error {
	return filepath.WalkDir(source, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		relative, err := filepath.Rel(source, name)
		if err != nil {
			return err
		}
		dest := filepath.Join(target, relative)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.Mkdir(dest, info.Mode().Perm())
		}
		if entry.Type()&os.ModeSymlink != 0 {
			link, err := os.Readlink(name)
			if err != nil {
				return err
			}
			return os.Symlink(link, dest)
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("unsupported file type: %s", name)
		}
		in, err := os.Open(name)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		return errors.Join(err, out.Close())
	})
}
