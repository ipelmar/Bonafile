package project

import (
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ipelmar/bonafile/src/patch"
)

// CreateMergePatch builds a proposal against the target accepted history using
// the shared prefix as a merge base. It does not modify either checkout.
func (s *Service) CreateMergePatch(ctx context.Context, target, source, checkpoint []string, info PatchInfo) (string, error) {
	return s.ResolveMerge(ctx, target, source, checkpoint, info, nil, nil)
}

func (s *Service) ResolveMerge(ctx context.Context, target, source, checkpoint []string, info PatchInfo, choices, edits map[string]string) (string, error) {
	info.Title = strings.TrimSpace(info.Title)
	info.Description = strings.TrimSpace(info.Description)
	if info.Title == "" || len(info.Title) > 1024 || len(info.Description) > 8192 {
		return "", errors.New("enter a merge title and an optional description")
	}
	common := 0
	for common < len(target) && common < len(source) && source[common] == target[common] {
		common++
	}
	if common == 0 {
		return "", errors.New("the branches have no common accepted history")
	}

	baseHistory := source[:common]
	if len(checkpoint) > common {
		if len(checkpoint) > len(source) || !slices.Equal(checkpoint, source[:len(checkpoint)]) {
			return "", errors.New("invalid source checkpoint")
		}
		baseHistory = checkpoint
	}

	history := s.newHistory(ctx, s.store)
	base, err := history.Load(ctx, baseHistory)
	if err != nil {
		return "", err
	}
	targetTree, err := history.Load(ctx, target)
	if err != nil {
		return "", err
	}
	sourceTree, err := history.Replay(ctx, base, source[len(baseHistory):])
	if err != nil {
		return "", err
	}
	conflicts := collisions(base, sourceTree, targetTree)
	merged := patch.Tree{Folders: maps.Clone(targetTree.Folders), Files: maps.Clone(targetTree.Files)}
	for _, name := range patch.Changed(base, sourceTree) {
		if _, covered := coveringConflict(conflicts, name); covered {
			continue
		}
		if _, conflict := conflicts[name]; !conflict {
			applyPath(merged, sourceTree, name)
		}
	}
	replacements, err := resolveMergePaths(ctx, s.dir, history, conflicts, base, sourceTree, targetTree, merged, choices, edits)
	if err != nil {
		return "", err
	}
	if patch.Equal(targetTree, merged) && len(conflicts) == 0 {
		return "", errors.New("there are no source changes to merge")
	}

	temp, err := os.MkdirTemp(s.dir, ".merge-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(temp)
	dir := filepath.Join(temp, "merge")
	if err := os.Mkdir(dir, 0700); err != nil {
		return "", err
	}
	if err := history.CreateFromConcurrent(ctx, dir, targetTree, merged, func(name string, out io.Writer) error {
		if text, ok := replacements[name]; ok {
			_, err := io.WriteString(out, text)
			return err
		}
		return history.Write(ctx, name, merged.Files[name], out)
	}); err != nil {
		return "", err
	}
	if err := writePatchInfo(dir, info); err != nil {
		return "", err
	}
	return s.publishPatch(ctx, dir, "", target)
}
