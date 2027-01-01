package project

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/ipelmar/bonafile/src/patch"
)

// localPatchStore replays staged and committed payloads without publishing them.
type localPatchStore struct {
	patch.Store
	dir string
}

func (s localPatchStore) CatPath(ctx context.Context, cid, name string, dest io.Writer) error {
	local, ok := strings.CutPrefix(cid, "local:")
	if !ok {
		return s.Store.CatPath(ctx, cid, name, dest)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if patch.Name(local) != nil {
		return fmt.Errorf("invalid local patch %q", local)
	}
	relative, err := patch.Relative(name)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if !strings.HasPrefix(local, ".index-") {
		local = filepath.Join("changes", local)
	}
	file, err := root.Open(filepath.Join(local, filepath.FromSlash(relative)))
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(dest, file)
	return err
}

func (s *Service) stagedTrees(ctx context.Context, dir string, d details) (*patch.History, patch.Tree, patch.Tree, error) {
	history := s.newHistory(ctx, localPatchStore{Store: s.store, dir: dir})
	refs := append([]string{}, d.Changes...)
	for _, commit := range d.Commits {
		refs = append(refs, "local:"+commit.ID)
	}
	head, err := history.Load(ctx, refs)
	if err != nil || d.Index == "" {
		return history, head, head, err
	}
	index, err := history.Replay(ctx, head, []string{"local:" + d.Index})
	return history, head, index, err
}

// A named regular file can be staged without hashing the rest of the
// checkout. Type changes still need the complete source tree.
func scanStageSource(ctx context.Context, root *os.Root, index patch.Tree, paths []string, all bool, tracked ...patch.Tree) (patch.Tree, error) {
	tracked = append(tracked, index)
	if all {
		return patch.Scan(ctx, root, tracked...)
	}
	selected := make([]string, 0, len(paths))
	for _, name := range paths {
		if name == "." {
			return patch.Tree{}, fmt.Errorf("use --all to select the whole checkout")
		}
		relative, err := patch.Relative(name)
		if err != nil {
			return patch.Tree{}, err
		}
		if err := protectPath(relative); err != nil {
			return patch.Tree{}, err
		}
		if _, wasDirectory := index.Folders[relative]; wasDirectory {
			return patch.Scan(ctx, root, tracked...)
		}
		for parent := path.Dir(relative); parent != "."; parent = path.Dir(parent) {
			if hasFile(index, parent) {
				return patch.Scan(ctx, root, tracked...)
			}
		}
		selected = append(selected, relative)
	}
	tree, exact, err := patch.ScanRegularFiles(ctx, root, selected, tracked...)
	if err != nil || exact {
		return tree, err
	}
	return patch.Scan(ctx, root, tracked...)
}

// selectPaths copies entire selected entries from source to target. A file
// can be staged independently of its siblings, including in a new directory.
func selectPaths(target, source patch.Tree, paths []string, all bool) (patch.Tree, error) {
	if all {
		return source, nil
	}
	next := patch.Tree{Folders: maps.Clone(target.Folders), Files: maps.Clone(target.Files)}
	for _, raw := range paths {
		if raw == "." {
			return patch.Tree{}, fmt.Errorf("use --all to select the whole checkout")
		}
		name, err := patch.Relative(raw)
		if err != nil {
			return patch.Tree{}, err
		}
		if err := protectPath(name); err != nil {
			return patch.Tree{}, err
		}
		_, targetDir := target.Folders[name]
		_, sourceDir := source.Folders[name]
		if !targetDir && !sourceDir && !hasFile(target, name) && !hasFile(source, name) {
			return patch.Tree{}, fmt.Errorf("unknown path %q; check the spelling with bonafile status", name)
		}
		// A child beneath a path that switched between file and directory
		// requires the parent's type change to be staged with it.
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			_, targetFile := next.Files[parent]
			_, sourceFile := source.Files[parent]
			if targetFile || sourceFile {
				name = parent
			}
		}
		removePath(next, name, true)
		for folder := range source.Folders {
			if patch.Within(folder, name) {
				next.Folders[folder] = struct{}{}
			}
		}
		for file, entry := range source.Files {
			if patch.Within(file, name) {
				next.Files[file] = entry
			}
		}
		if _, folder := next.Folders[name]; folder || hasFile(next, name) {
			for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
				next.Folders[parent] = struct{}{}
			}
		}
	}
	return next, nil
}

func hasFile(tree patch.Tree, name string) bool {
	_, ok := tree.Files[name]
	return ok
}
