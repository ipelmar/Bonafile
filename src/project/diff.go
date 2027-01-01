package project

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ipelmar/bonafile/src/patch"
)

// FileDiff contains the before and after bytes for one changed file. A nil
// Before or After indicates an added or deleted file respectively.
type FileDiff struct {
	Path         string
	Before       []byte
	After        []byte
	BeforeExists bool
	AfterExists  bool
	Binary       bool
}

// Diff returns either the staged (HEAD -> index) or unstaged (index -> worktree)
// file changes for a checkout.
func (s *Service) Diff(ctx context.Context, name string, staged bool) ([]FileDiff, error) {
	dir, unlock, err := s.project(name)
	if err != nil {
		return nil, err
	}
	defer unlock()
	d, err := readDetails(dir)
	if err != nil {
		return nil, err
	}
	if err := requireActiveCheckout(d); err != nil {
		return nil, err
	}
	h, head, index, err := s.stagedTrees(ctx, dir, d)
	if err != nil {
		return nil, err
	}
	before, after := index, patch.Tree{}
	if staged {
		before, after = head, index
	} else {
		after, err = s.workingTree(ctx, d.Path, head, index)
		if err != nil {
			return nil, err
		}
	}
	root, err := os.OpenRoot(d.Path)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	result := make([]FileDiff, 0)
	for _, path := range patch.Changed(before, after) {
		oldFile, oldOK := before.Files[path]
		newFile, newOK := after.Files[path]
		if !oldOK && !newOK {
			continue
		}
		entry := FileDiff{Path: path, Binary: !patch.IsLineText(path), BeforeExists: oldOK, AfterExists: newOK}
		if oldOK {
			var data bytes.Buffer
			if err := h.Write(ctx, path, oldFile, &data); err != nil {
				return nil, fmt.Errorf("read previous %s: %w", path, err)
			}
			entry.Before = data.Bytes()
		}
		if newOK {
			if staged {
				var data bytes.Buffer
				if err := h.Write(ctx, path, newFile, &data); err != nil {
					return nil, fmt.Errorf("read staged %s: %w", path, err)
				}
				entry.After = data.Bytes()
			} else {
				file, err := root.Open(filepath.FromSlash(path))
				if err != nil {
					return nil, fmt.Errorf("read working file %s: %w", path, err)
				}
				data, readErr := io.ReadAll(file)
				closeErr := file.Close()
				if err := errors.Join(readErr, closeErr); err != nil {
					return nil, fmt.Errorf("read working file %s: %w", path, err)
				}
				entry.After = data
			}
		}
		result = append(result, entry)
	}
	return result, nil
}

// Restore resets selected paths to the index (unstaged restore) or removes
// them from the index (staged restore).
func (s *Service) Restore(ctx context.Context, name string, paths []string, all, staged bool) error {
	_, err := s.RestoreWithBackup(ctx, name, paths, all, staged)
	return err
}

// RestoreWithBackup returns the location of displaced files, if any.
func (s *Service) RestoreWithBackup(ctx context.Context, name string, paths []string, all, staged bool) (string, error) {
	if staged {
		return "", s.Stage(ctx, name, paths, all, true)
	}
	if !all && len(paths) == 0 {
		return "", errors.New("select files or folders to restore")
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
	if err := requireWritable(d); err != nil {
		return "", err
	}
	h, head, index, err := s.stagedTrees(ctx, dir, d)
	if err != nil {
		return "", err
	}
	work, err := s.workingTree(ctx, d.Path, head, index)
	if err != nil {
		return "", err
	}
	target, err := selectPaths(work, index, paths, all)
	if err != nil {
		return "", err
	}
	if patch.Equal(work, target) {
		return "", nil
	}
	root := filepath.Join(d.Path, ".patches", "recovery")
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	recovery, err := os.MkdirTemp(root, "discard-")
	if err != nil {
		return "", err
	}
	if err := s.replaceCheckout(ctx, dir, d, h, work, target, replacementOptions{recoveryDir: recovery}); err != nil {
		_ = os.Remove(recovery)
		return "", err
	}
	return filepath.Join(recovery, "files"), nil
}

// FormatDiff writes a unified diff with line-numbered hunks.
func FormatDiff(out io.Writer, diff FileDiff) error {
	if _, err := fmt.Fprintf(out, "diff --git a/%s b/%s\n", diff.Path, diff.Path); err != nil {
		return err
	}
	if diff.Binary {
		if !diff.BeforeExists {
			_, err := fmt.Fprintln(out, "  binary file added")
			return err
		}
		if !diff.AfterExists {
			_, err := fmt.Fprintln(out, "  binary file deleted")
			return err
		}
		_, err := fmt.Fprintln(out, "  binary file changed")
		return err
	}
	oldLines, newLines := splitLines(diff.Before, diff.BeforeExists), splitLines(diff.After, diff.AfterExists)
	if !diff.BeforeExists && !diff.AfterExists {
		return nil
	}
	if len(oldLines) == 0 && len(newLines) == 0 {
		if !diff.BeforeExists {
			_, err := fmt.Fprintln(out, "+ (empty file)")
			return err
		}
		if !diff.AfterExists {
			_, err := fmt.Fprintln(out, "- (empty file)")
			return err
		}
		return nil
	}
	oldPath, newPath := "a/"+diff.Path, "b/"+diff.Path
	if !diff.BeforeExists {
		oldPath = "/dev/null"
	}
	if !diff.AfterExists {
		newPath = "/dev/null"
	}
	if _, err := fmt.Fprintf(out, "--- %s\n+++ %s\n", oldPath, newPath); err != nil {
		return err
	}
	leading, trailing := sharedDiffContext(oldLines, newLines)
	if leading == len(oldLines) && leading == len(newLines) {
		return nil
	}
	skippedBefore, skippedAfter := max(0, leading-3), max(0, trailing-3)
	oldLines = oldLines[skippedBefore : len(oldLines)-skippedAfter]
	newLines = newLines[skippedBefore : len(newLines)-skippedAfter]
	if len(oldLines) > 2000 || len(newLines) > 2000 || len(newLines) > 0 && len(oldLines) > 2_000_000/len(newLines) {
		if _, err := fmt.Fprintf(out, "@@ -%s +%s @@\n", lineRange(skippedBefore, len(oldLines)), lineRange(skippedBefore, len(newLines))); err != nil {
			return err
		}
		leading -= skippedBefore
		trailing -= skippedAfter
		for _, line := range oldLines[:leading] {
			if _, err := writeDiffLine(out, ' ', line); err != nil {
				return err
			}
		}
		for _, line := range oldLines[leading : len(oldLines)-trailing] {
			if _, err := writeDiffLine(out, '-', line); err != nil {
				return err
			}
		}
		for _, line := range newLines[leading : len(newLines)-trailing] {
			if _, err := writeDiffLine(out, '+', line); err != nil {
				return err
			}
		}
		for _, line := range oldLines[len(oldLines)-trailing:] {
			if _, err := writeDiffLine(out, ' ', line); err != nil {
				return err
			}
		}
		return nil
	}
	matrixRows := len(oldLines) + 1
	cols := len(newLines) + 1
	lcs := make([]uint32, matrixRows*cols)
	for i := len(oldLines) - 1; i >= 0; i-- {
		for j := len(newLines) - 1; j >= 0; j-- {
			cell := i*cols + j
			if oldLines[i] == newLines[j] {
				lcs[cell] = lcs[(i+1)*cols+j+1] + 1
			} else if lcs[(i+1)*cols+j] >= lcs[i*cols+j+1] {
				lcs[cell] = lcs[(i+1)*cols+j]
			} else {
				lcs[cell] = lcs[i*cols+j+1]
			}
		}
	}
	type row struct {
		kind byte
		text string
	}
	rows := make([]row, 0, len(oldLines)+len(newLines))
	for i, j := 0, 0; i < len(oldLines) || j < len(newLines); {
		if i < len(oldLines) && j < len(newLines) && oldLines[i] == newLines[j] {
			rows = append(rows, row{' ', oldLines[i]})
			i++
			j++
			continue
		}
		if i < len(oldLines) && (j == len(newLines) || lcs[(i+1)*cols+j] >= lcs[i*cols+j+1]) {
			rows = append(rows, row{'-', oldLines[i]})
			i++
			continue
		}
		if j < len(newLines) {
			rows = append(rows, row{'+', newLines[j]})
			j++
		}
	}
	type span struct{ start, end int }
	hunks := make([]span, 0)
	for i, row := range rows {
		if row.kind == ' ' {
			continue
		}
		start, end := max(0, i-3), min(len(rows), i+4)
		if len(hunks) > 0 && start <= hunks[len(hunks)-1].end {
			hunks[len(hunks)-1].end = max(hunks[len(hunks)-1].end, end)
		} else {
			hunks = append(hunks, span{start, end})
		}
	}
	oldBefore, newBefore := skippedBefore, skippedBefore
	rowCursor := 0
	for _, hunk := range hunks {
		oldCount, newCount := 0, 0
		for _, row := range rows[rowCursor:hunk.start] {
			if row.kind != '+' {
				oldBefore++
			}
			if row.kind != '-' {
				newBefore++
			}
		}
		for _, row := range rows[hunk.start:hunk.end] {
			if row.kind != '+' {
				oldCount++
			}
			if row.kind != '-' {
				newCount++
			}
		}
		if _, err := fmt.Fprintf(out, "@@ -%s +%s @@\n", lineRange(oldBefore, oldCount), lineRange(newBefore, newCount)); err != nil {
			return err
		}
		for _, row := range rows[hunk.start:hunk.end] {
			if _, err := writeDiffLine(out, row.kind, row.text); err != nil {
				return err
			}
		}
		oldBefore += oldCount
		newBefore += newCount
		rowCursor = hunk.end
	}
	return nil
}

func sharedDiffContext(before, after []string) (leading, trailing int) {
	common := min(len(before), len(after))
	for leading < common && before[leading] == after[leading] {
		leading++
	}
	for trailing < common-leading && before[len(before)-1-trailing] == after[len(after)-1-trailing] {
		trailing++
	}
	return leading, trailing
}

func lineRange(before, count int) string {
	if count == 0 {
		return fmt.Sprintf("%d,0", before)
	}
	return fmt.Sprintf("%d,%d", before+1, count)
}

func splitLines(data []byte, exists bool) []string {
	if !exists || len(data) == 0 {
		return nil
	}
	lines := strings.SplitAfter(string(data), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func writeDiffLine(out io.Writer, kind byte, line string) (int, error) {
	if !strings.HasSuffix(line, "\n") {
		line += "\n\\ No newline at end of file\n"
	}
	return fmt.Fprintf(out, "%c%s", kind, line)
}
