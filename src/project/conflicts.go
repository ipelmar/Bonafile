package project

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ipelmar/bonafile/src/patch"
)

type Conflicts struct {
	Folders []string            `json:"folders"`
	Files   map[string][]string `json:"files"`
}

type FolderResolution struct {
	Name   string `json:"foldername"`
	Action int    `json:"action"`
}

type FileResolution struct {
	Name   string `json:"filename"`
	Action int    `json:"action"`
}

type Resolution struct {
	Folders []FolderResolution          `json:"folders"`
	Files   map[string][]FileResolution `json:"files"`
}

const (
	ResolutionUseIncoming = 1
	ResolutionDelete      = 2
	ResolutionKeepLocal   = 3

	useIncoming = ResolutionUseIncoming
	deletePath  = ResolutionDelete
	keepLocal   = ResolutionKeepLocal
)

func (s *Service) Conflicts(ctx context.Context, name string, changes []string) (int, Conflicts, error) {
	result := Conflicts{Folders: []string{}, Files: map[string][]string{}}
	dir, unlock, err := s.project(name)
	if err != nil {
		return 0, result, err
	}
	defer unlock()
	d, err := readDetails(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return Untracked, result, nil
	}
	if err != nil {
		return 0, result, err
	}
	if slices.Equal(d.Changes, changes) {
		return Current, result, nil
	}
	d, recognized, err := reconcileCommits(d, changes)
	if err != nil {
		return 0, result, err
	}
	d.Changes = recognized
	_, base, next, local, err := s.trees(ctx, d, changes)
	if err != nil {
		return 0, result, err
	}
	for name, folder := range collisions(base, next, local) {
		if folder {
			result.Folders = append(result.Folders, name)
			continue
		}
		dir, base := path.Split(name)
		dir = strings.TrimSuffix(dir, "/")
		result.Files[dir] = append(result.Files[dir], base)
	}
	slices.Sort(result.Folders)
	for _, files := range result.Files {
		slices.Sort(files)
	}
	return Outdated, result, nil
}

func (s *Service) trees(ctx context.Context, d details, cids []string) (*patch.History, patch.Tree, patch.Tree, patch.Tree, error) {
	h, base, next, err := s.historyTrees(ctx, d, cids)
	if err != nil {
		return nil, patch.Tree{}, patch.Tree{}, patch.Tree{}, err
	}
	state, err := s.checkoutState(filepath.Join(s.dir, d.Name))
	if err != nil {
		return nil, patch.Tree{}, patch.Tree{}, patch.Tree{}, err
	}
	_, head, index, err := s.stagedTrees(ctx, state, d)
	if err != nil {
		return nil, patch.Tree{}, patch.Tree{}, patch.Tree{}, err
	}
	local, err := s.workingTree(ctx, d.Path, base, head, index)
	return h, base, next, local, err
}

func (s *Service) historyTrees(ctx context.Context, d details, cids []string) (*patch.History, patch.Tree, patch.Tree, error) {
	h := s.newHistory(ctx, s.store)
	base, err := h.Load(ctx, d.Changes)
	if err != nil {
		return nil, patch.Tree{}, patch.Tree{}, err
	}
	next := base
	if hasPrefix(cids, d.Changes) {
		if len(cids) > len(d.Changes) {
			next, err = h.Replay(ctx, base, cids[len(d.Changes):])
		}
	} else {
		next, err = h.Load(ctx, cids)
	}
	if err != nil {
		return nil, patch.Tree{}, patch.Tree{}, err
	}
	return h, base, next, nil
}

func samePath(left, right patch.Tree, name string) bool {
	_, ldir := left.Folders[name]
	_, rdir := right.Folders[name]
	lfile, lok := left.Files[name]
	rfile, rok := right.Files[name]
	return ldir == rdir && lok == rok && lfile.Hash == rfile.Hash
}

func collisions(base, next, local patch.Tree) map[string]bool {
	return collisionsForPaths(base, next, local, patch.Changed(base, next))
}

func collisionsForPaths(base, next, local patch.Tree, remotePaths []string) map[string]bool {
	conflicts := map[string]bool{}
	localPaths := patch.Changed(base, local)
	localChanged := make(map[string]bool, len(localPaths))
	for _, name := range localPaths {
		localChanged[name] = true
	}
	for _, name := range remotePaths {
		if localChanged[name] && !samePath(local, next, name) {
			conflicts[name] = isFolder(name, base, local, next)
		}
		if _, incomingFolder := next.Folders[name]; !incomingFolder {
			if _, wasFolder := base.Folders[name]; wasFolder {
				for _, candidate := range localPaths {
					if candidate != name && patch.Within(candidate, name) && !samePath(local, next, candidate) {
						conflicts[name] = true
						break
					}
				}
			}
		}
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			_, incomingFolder := next.Folders[parent]
			_, localFolder := local.Folders[parent]
			if incomingFolder && localChanged[parent] && !localFolder {
				conflicts[parent] = true
			}
		}
	}
	for name := range conflicts {
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if conflicts[parent] {
				delete(conflicts, name)
				break
			}
		}
	}
	return conflicts
}

func isFolder(name string, trees ...patch.Tree) bool {
	for _, tree := range trees {
		if _, ok := tree.Folders[name]; ok {
			return true
		}
	}
	return false
}

func resolutionActions(r Resolution) (map[string]int, error) {
	actions := map[string]int{}
	for _, folder := range r.Folders {
		// Some older browser builds sent unresolved folder names as strings.
		if folder.Name == "" {
			continue
		}
		name, err := patch.Relative(folder.Name)
		if err != nil {
			return nil, err
		}
		actions[name] = folder.Action
	}
	for dir, files := range r.Files {
		if dir != "" {
			var err error
			dir, err = patch.Relative(dir)
			if err != nil {
				return nil, err
			}
		}
		for _, file := range files {
			if err := patch.Name(file.Name); err != nil {
				return nil, err
			}
			actions[path.Join(dir, file.Name)] = file.Action
		}
	}
	return actions, nil
}

func coveringConflict(conflicts map[string]bool, name string) (string, bool) {
	for candidate := name; candidate != "."; candidate = path.Dir(candidate) {
		if conflicts[candidate] {
			return candidate, true
		}
	}
	return "", false
}
