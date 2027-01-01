package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ipelmar/bonafile/src/patch"
)

func drafts(dir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(dir, "changes"))
	if err != nil {
		return nil, err
	}
	values := map[string]int64{}
	names := []string{}
	for _, entry := range entries {
		stamp, err := timestamp(entry.Name())
		if entry.IsDir() && err == nil {
			values[entry.Name()] = stamp
			names = append(names, entry.Name())
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		if values[a] < values[b] {
			return -1
		}
		if values[a] > values[b] {
			return 1
		}
		return strings.Compare(a, b)
	})
	return names, nil
}

func timestamp(name string) (int64, error) {
	stamp, ok := strings.CutPrefix(name, "patch-")
	if !ok || patch.Name(name) != nil {
		return 0, fmt.Errorf("invalid saved change %q", name)
	}
	first, second, precise := strings.Cut(stamp, "-")
	seconds, err := strconv.ParseInt(first, 10, 64)
	if err != nil || seconds < 0 || seconds > 9_000_000_000 {
		return 0, fmt.Errorf("invalid saved change %q", name)
	}
	if !precise {
		return seconds * 1e9, nil
	}
	nanos, err := strconv.ParseInt(second, 10, 64)
	if err != nil || nanos < 0 || nanos >= 1e9 {
		return 0, fmt.Errorf("invalid saved change %q", name)
	}
	return seconds*1e9 + nanos, nil
}

func withLatest(dir string, base patch.Tree, names []string) (patch.Tree, error) {
	if len(names) == 0 {
		return base, nil
	}
	last := names[len(names)-1]
	f, err := os.Open(filepath.Join(dir, "changes", last, "patch_json.json"))
	if err != nil {
		return patch.Tree{}, err
	}
	defer f.Close()
	return base.WithDraft(f)
}

func (s *Service) MyChanges(ctx context.Context, name string, cids []string) ([]string, bool, error) {
	dir, unlock, err := s.project(name)
	if err != nil {
		return nil, false, err
	}
	defer unlock()
	d, err := readDetails(dir)
	if err != nil {
		return nil, false, err
	}
	names, err := drafts(dir)
	if err != nil {
		return nil, false, err
	}
	base, err := s.newHistory(ctx, s.store).Load(ctx, cids)
	if err != nil {
		return nil, false, err
	}
	latest, err := withLatest(dir, base, names)
	if err != nil {
		// A draft may refer to files from an older accepted history.
		return slices.DeleteFunc(names, func(name string) bool { return slices.Contains(d.Hidden, name) }), true, nil
	}
	_, head, index, err := s.stagedTrees(ctx, dir, d)
	if err != nil {
		return nil, false, err
	}
	current, err := s.workingTree(ctx, d.Path, latest, head, index)
	if err != nil {
		return nil, false, err
	}
	return slices.DeleteFunc(names, func(name string) bool { return slices.Contains(d.Hidden, name) }), !patch.Equal(current, latest), nil
}

func (s *Service) Save(ctx context.Context, name string, cids []string) (int, error) {
	dir, unlock, err := s.project(name)
	if err != nil {
		return 0, err
	}
	defer unlock()
	d, err := readDetails(dir)
	if err != nil {
		return 0, err
	}
	if err := requireWritable(d); err != nil {
		return 0, err
	}
	workspace, err := s.resolveWorkspace(d.Path)
	if err != nil {
		return 0, err
	}
	if !slices.Equal(d.Changes, cids) {
		return 0, errors.New("update the local checkout before saving a draft against the latest history")
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	h := s.newHistory(ctx, s.store)
	base, err := h.Load(ctx, cids)
	if err != nil {
		return 0, err
	}
	names, err := drafts(dir)
	if err != nil {
		return 0, err
	}
	latest, draftErr := withLatest(dir, base, names)
	_, head, index, err := s.stagedTrees(ctx, dir, d)
	if err != nil {
		return 0, err
	}
	work, err := patch.Scan(ctx, root, base, latest, head, index)
	if err != nil {
		return 0, err
	}
	if patch.Equal(work, base) || (draftErr == nil && patch.Equal(work, latest)) {
		return NoChanges, nil
	}
	changes := filepath.Join(dir, "changes")
	stage, err := os.MkdirTemp(changes, ".save-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(stage)
	if err := h.Create(ctx, stage, root, base, work); err != nil {
		return 0, err
	}
	now := time.Now()
	target := filepath.Join(changes, fmt.Sprintf("patch-%d-%09d", now.Unix(), now.Nanosecond()))
	if err := os.Rename(stage, target); err != nil {
		return 0, err
	}
	return Saved, nil
}

func (s *Service) Upload(ctx context.Context, name, change string, keepVisible bool) (string, error) {
	if _, err := timestamp(change); err != nil {
		return "", err
	}
	dir, unlock, err := s.project(name)
	if err != nil {
		return "", err
	}
	defer unlock()
	d, err := readDetails(dir)
	if err != nil {
		return "", err
	}
	names, err := drafts(dir)
	if err != nil {
		return "", err
	}
	if !slices.Contains(names, change) {
		return "", fs.ErrNotExist
	}
	base, err := s.newHistory(ctx, s.store).Load(ctx, d.Changes)
	if err != nil {
		return "", err
	}
	latest, err := withLatest(dir, base, names)
	if err != nil {
		return "", err
	}
	_, head, index, err := s.stagedTrees(ctx, dir, d)
	if err != nil {
		return "", err
	}
	work, err := s.workingTree(ctx, d.Path, latest, head, index)
	if err != nil {
		return "", err
	}
	if !patch.Equal(work, latest) {
		return "", ErrUnsaved
	}
	cid, err := s.publishPatch(ctx, filepath.Join(dir, "changes", change), name, d.Changes)
	if err != nil {
		return "", err
	}
	if keepVisible {
		return cid, nil
	}
	return cid, hideDraft(dir, d, change)
}

func (s *Service) ConfirmUpload(name, change string) error {
	if _, err := timestamp(change); err != nil {
		return err
	}
	dir, unlock, err := s.project(name)
	if err != nil {
		return err
	}
	defer unlock()
	d, err := readDetails(dir)
	if err != nil {
		return err
	}
	names, err := drafts(dir)
	if err != nil {
		return err
	}
	if !slices.Contains(names, change) {
		return fs.ErrNotExist
	}
	return hideDraft(dir, d, change)
}

func hideDraft(dir string, d details, change string) error {
	if slices.Contains(d.Hidden, change) {
		return nil
	}
	d.Hidden = append(d.Hidden, change)
	return writeDetails(dir, d)
}

func (s *Service) DeleteDraft(name, change string) error {
	if _, err := timestamp(change); err != nil {
		return err
	}
	dir, unlock, err := s.project(name)
	if err != nil {
		return err
	}
	defer unlock()
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.RemoveAll(filepath.Join("changes", change))
}
