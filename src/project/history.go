package project

import (
	"bytes"
	"context"
	"fmt"
	"slices"

	"github.com/ipelmar/bonafile/src/patch"
)

// HistoryDiff compares one accepted patch with its first-parent history.
func (s *Service) HistoryDiff(ctx context.Context, changes []string, index int) ([]FileDiff, error) {
	if index < 0 || index >= len(changes) {
		return nil, fmt.Errorf("commit index %d is outside the accepted history", index)
	}
	h := s.newHistory(ctx, s.store)
	before, err := h.Load(ctx, changes[:index])
	if err != nil {
		return nil, err
	}
	after, err := h.Load(ctx, changes[:index+1])
	if err != nil {
		return nil, err
	}
	result := make([]FileDiff, 0)
	for _, name := range patch.Changed(before, after) {
		oldFile, oldExists := before.Files[name]
		newFile, newExists := after.Files[name]
		if !oldExists && !newExists {
			continue
		}
		entry := FileDiff{Path: name, Binary: !patch.IsLineText(name), BeforeExists: oldExists, AfterExists: newExists}
		if oldExists {
			var content bytes.Buffer
			if err := h.Write(ctx, name, oldFile, &content); err != nil {
				return nil, fmt.Errorf("read previous %s: %w", name, err)
			}
			entry.Before = content.Bytes()
		}
		if newExists {
			var content bytes.Buffer
			if err := h.Write(ctx, name, newFile, &content); err != nil {
				return nil, fmt.Errorf("read updated %s: %w", name, err)
			}
			entry.After = content.Bytes()
		}
		result = append(result, entry)
	}
	return result, nil
}

// HistoryBlame attributes the current accepted version of a text file to patches.
func (s *Service) HistoryBlame(ctx context.Context, changes []string, name string) ([]patch.BlameLine, error) {
	return s.newHistory(ctx, s.store).Blame(ctx, name, changes)
}

// HistoryCommitIndex finds a patch in the current accepted history.
func HistoryCommitIndex(changes []string, cid string) int {
	return slices.Index(changes, cid)
}
