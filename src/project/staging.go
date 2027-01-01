package project

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ipelmar/bonafile/src/patch"
)

type PathChange struct {
	Path      string `json:"path"`
	Kind      string `json:"kind"`
	Directory bool   `json:"directory"`
}

type WorkStatus struct {
	Rebase   *RebaseProgress `json:"rebase,omitempty"`
	Staged   []PathChange    `json:"staged"`
	Unstaged []PathChange    `json:"unstaged"`
	Commits  []LocalCommit   `json:"commits"`
	Changes  []string        `json:"changes"`
}

func changesBetween(before, after patch.Tree) []PathChange {
	result := []PathChange{}
	for _, name := range patch.Changed(before, after) {
		_, wasDir := before.Folders[name]
		_, isDir := after.Folders[name]
		wasPresent := wasDir || hasFile(before, name)
		isPresent := isDir || hasFile(after, name)
		kind := "modified"
		if !wasPresent {
			kind = "added"
		} else if !isPresent {
			kind = "deleted"
		}
		result = append(result, PathChange{name, kind, wasDir || isDir})
	}
	return result
}

func (s *Service) WorkStatus(ctx context.Context, name string) (WorkStatus, error) {
	dir, unlock, err := s.project(name)
	if err != nil {
		return WorkStatus{}, err
	}
	defer unlock()
	d, err := readDetails(dir)
	if err != nil {
		return WorkStatus{}, err
	}
	if err := requireActiveCheckout(d); err != nil {
		return WorkStatus{}, err
	}
	_, head, index, err := s.stagedTrees(ctx, dir, d)
	if err != nil {
		return WorkStatus{}, err
	}
	work, err := s.workingTree(ctx, d.Path, head, index)
	if err != nil {
		return WorkStatus{}, err
	}
	return WorkStatus{
		Rebase: progress(d), Staged: changesBetween(head, index), Unstaged: changesBetween(index, work),
		Commits: append([]LocalCommit{}, d.Commits...), Changes: append([]string{}, d.Changes...),
	}, nil
}

func (s *Service) Stage(ctx context.Context, name string, paths []string, all, unstage bool) error {
	if !all && len(paths) == 0 {
		return errors.New("select files or folders first")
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
	if err := requireWritable(d); err != nil {
		return err
	}
	history, head, index, err := s.stagedTrees(ctx, dir, d)
	if err != nil {
		return err
	}

	source := head
	var root *os.Root
	if !unstage {
		workspace, err := s.resolveWorkspace(d.Path)
		if err != nil {
			return err
		}
		root, err = os.OpenRoot(workspace)
		if err != nil {
			return err
		}
		defer root.Close()
		source, err = scanStageSource(ctx, root, index, paths, all, head)
		if err != nil {
			return err
		}
	}
	next, err := selectPaths(index, source, paths, all)
	if err != nil {
		return err
	}
	if patch.Equal(index, next) {
		return nil
	}
	old := d.Index
	d.Index = ""
	if !patch.Equal(head, next) {
		stage, err := os.MkdirTemp(dir, ".index-")
		if err != nil {
			return err
		}
		read := func(name string, out io.Writer) error {
			file := next.Files[name]
			if previous, exists := index.Files[name]; exists && previous.Hash == file.Hash {
				return history.Write(ctx, name, previous, out)
			}
			if unstage {
				return history.Write(ctx, name, file, out)
			}
			in, err := root.Open(filepath.FromSlash(name))
			if err != nil {
				return err
			}
			defer in.Close()
			_, err = io.Copy(out, in)
			return err
		}
		if err := history.CreateFromConcurrent(ctx, stage, head, next, read); err != nil {
			os.RemoveAll(stage)
			return err
		}
		d.Index = filepath.Base(stage)
	}
	if err := writeDetails(dir, d); err != nil {
		removeIndex(dir, d.Index)
		return err
	}
	removeIndex(dir, old)
	return nil
}

func removeIndex(dir, name string) {
	if strings.HasPrefix(name, ".index-") && patch.Name(name) == nil {
		_ = os.RemoveAll(filepath.Join(dir, name))
	}
}

func (s *Service) Commit(ctx context.Context, name, message, description string, amend bool) (LocalCommit, error) {
	message = strings.TrimSpace(message)
	dir, unlock, err := s.project(name)
	if err != nil {
		return LocalCommit{}, err
	}
	defer unlock()
	d, err := readDetails(dir)
	if err != nil {
		return LocalCommit{}, err
	}
	if err := requireWritable(d); err != nil {
		return LocalCommit{}, err
	}
	if d.Index == "" {
		return LocalCommit{}, errors.New("stage changes before committing")
	}
	if amend {
		if len(d.Commits) == 0 || d.Commits[len(d.Commits)-1].CID != "" {
			return LocalCommit{}, errors.New("only the last unpublished commit can be amended")
		}
		if message == "" {
			message = d.Commits[len(d.Commits)-1].Message
		}
	}
	description = strings.TrimSpace(description)
	if amend && description == "" {
		description = d.Commits[len(d.Commits)-1].Description
	}
	if len(description) > 8192 {
		return LocalCommit{}, errors.New("enter a description of up to 8192 bytes")
	}
	if message == "" || len(message) > 1024 {
		return LocalCommit{}, errors.New("enter a commit message of up to 1024 bytes")
	}
	history, head, index, err := s.stagedTrees(ctx, dir, d)
	if err != nil {
		return LocalCommit{}, err
	}
	if patch.Equal(head, index) {
		return LocalCommit{}, errors.New("there are no staged changes")
	}
	if !amend {
		return saveCommit(ctx, dir, d, history, head, index, message, description)
	}
	last := d.Commits[len(d.Commits)-1]
	d.Commits = d.Commits[:len(d.Commits)-1]
	previous := d
	previous.Index = ""
	_, before, _, err := s.stagedTrees(ctx, dir, previous)
	if err != nil {
		return LocalCommit{}, err
	}
	if patch.Equal(before, index) {
		return LocalCommit{}, errors.New("the combined commit would be empty")
	}
	commit, err := saveCommit(ctx, dir, d, history, before, index, message, description)
	saved := slices.ContainsFunc(d.Reflog, func(r Revision) bool {
		return slices.ContainsFunc(r.Commits, func(c LocalCommit) bool { return c.ID == last.ID })
	})
	if err == nil && !saved && patch.Name(last.ID) == nil && strings.HasPrefix(last.ID, "commit-") {
		_ = os.RemoveAll(filepath.Join(dir, "changes", last.ID))
	}
	return commit, err
}

func saveCommit(ctx context.Context, dir string, d details, history *patch.History, head, index patch.Tree, message, description string) (LocalCommit, error) {
	commitDir, err := os.MkdirTemp(filepath.Join(dir, "changes"), "commit-")
	if err != nil {
		return LocalCommit{}, err
	}
	commit := LocalCommit{ID: filepath.Base(commitDir), Message: message, Description: description}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(commitDir)
		}
	}()
	if err := history.CreateFromConcurrent(ctx, commitDir, head, index, func(name string, out io.Writer) error {
		return history.Write(ctx, name, index.Files[name], out)
	}); err != nil {
		return LocalCommit{}, err
	}
	if err := writePatchInfo(commitDir, PatchInfo{Title: message, Description: description, CommitID: commit.ID}); err != nil {
		return LocalCommit{}, err
	}
	old := d.Index
	d.Index = ""
	d.Commits = append(d.Commits, commit)
	if err := writeDetails(dir, d); err != nil {
		return LocalCommit{}, err
	}
	ok = true
	removeIndex(dir, old)
	return commit, nil
}
