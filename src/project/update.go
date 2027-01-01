package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"

	"github.com/ipelmar/bonafile/src/patch"
)

func (s *Service) Update(ctx context.Context, name string, changes []string, resolution Resolution) error {
	dir, unlock, err := s.project(name)
	if err != nil {
		return err
	}
	defer unlock()
	d, err := readDetails(dir)
	if err != nil {
		return err
	}
	return s.update(ctx, dir, d, changes, resolution)
}

// Accept records confirmed chain changes through the same three-way update.
func (s *Service) Accept(ctx context.Context, name, cid string, remove bool) error {
	if err := patch.Name(cid); err != nil {
		return err
	}
	dir, unlock, err := s.project(name)
	if err != nil {
		return err
	}
	defer unlock()
	d, err := readDetails(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	changes := slices.Clone(d.Changes)
	if remove {
		changes = slices.DeleteFunc(changes, func(change string) bool { return change == cid })
	} else if !slices.Contains(changes, cid) {
		changes = append(changes, cid)
	}
	return s.update(ctx, dir, d, changes, Resolution{})
}

func (s *Service) update(ctx context.Context, dir string, d details, changes []string, resolution Resolution) error {
	if err := requireWritable(d); err != nil {
		return err
	}
	if slices.Equal(d.Changes, changes) {
		return nil
	}
	d, recognized, err := reconcileCommits(d, changes)
	if err != nil {
		return err
	}
	d.Changes = recognized
	h, base, next, err := s.historyTrees(ctx, d, changes)
	if err != nil {
		return err
	}
	actions, err := resolutionActions(resolution)
	if err != nil {
		return err
	}
	incoming := patch.Changed(base, next)
	d.Changes = changes
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(incoming) == 0 {
		return writeDetails(dir, d)
	}
	// A clean match on every touched file proves there are no conflicts.
	// Other paths stay untouched, including untracked and locally edited files.
	handled, err := s.applyInPlaceTextChanges(ctx, dir, d, h, base, next, incoming)
	if handled || err != nil {
		return err
	}
	local, err := s.workingTree(ctx, d.Path)
	if err != nil {
		return err
	}
	conflicts := collisionsForPaths(base, next, local, incoming)
	for name := range conflicts {
		switch actions[name] {
		case useIncoming, deletePath, keepLocal:
		default:
			return fmt.Errorf("choose a resolution for %q", name)
		}
	}

	target := patch.Tree{Folders: maps.Clone(local.Folders), Files: maps.Clone(local.Files)}
	for _, name := range incoming {
		if _, folderConflict := coveringConflict(conflicts, name); folderConflict {
			continue
		}
		if _, fileConflict := conflicts[name]; !fileConflict {
			applyPath(target, next, name)
		}
	}
	for name, folder := range conflicts {
		switch actions[name] {
		case keepLocal:
		case deletePath:
			removePath(target, name, folder)
		case useIncoming:
			removePath(target, name, folder)
			applyPath(target, next, name)
			if folder {
				for candidate := range next.Folders {
					if patch.Within(candidate, name) {
						applyPath(target, next, candidate)
					}
				}
				for candidate := range next.Files {
					if patch.Within(candidate, name) {
						applyPath(target, next, candidate)
					}
				}
			}
		}
	}
	if patch.Equal(local, target) {
		return writeDetails(dir, d)
	}
	return s.replaceCheckout(ctx, dir, d, h, local, target, replacementOptions{historyBase: &base})
}

func applyPath(target, source patch.Tree, name string) {
	delete(target.Folders, name)
	delete(target.Files, name)
	if _, folder := source.Folders[name]; folder {
		target.Folders[name] = struct{}{}
	}
	if file, exists := source.Files[name]; exists {
		target.Files[name] = file
	}
}

func removePath(t patch.Tree, name string, folder bool) {
	delete(t.Files, name)
	delete(t.Folders, name)
	if folder {
		maps.DeleteFunc(t.Files, func(candidate string, _ patch.File) bool { return patch.Within(candidate, name) })
		maps.DeleteFunc(t.Folders, func(candidate string, _ struct{}) bool { return patch.Within(candidate, name) })
	}
}
