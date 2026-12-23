package project

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ipelmar/bonafile/src/patch"
)

type MergeConflicts struct {
	Paths    []string
	Editable []string
}

func (e *MergeConflicts) Error() string { return "merge conflicts in " + strings.Join(e.Paths, ", ") }

func resolveMergePaths(ctx context.Context, dir string, h *patch.History, conflicts map[string]bool, base, source, target, merged patch.Tree, choices, edits map[string]string) (map[string]string, error) {
	texts := map[string]string{}
	for name := range choices {
		if _, ok := conflicts[name]; !ok {
			return nil, fmt.Errorf("%q is no longer a conflict", name)
		}
	}
	for name := range edits {
		if choices[name] != "edit" {
			return nil, fmt.Errorf("unexpected edited content for %q", name)
		}
	}
	var pending, editable []string
	for _, name := range slices.Sorted(maps.Keys(conflicts)) {
		switch choices[name] {
		case "target":
			continue
		case "delete":
			removePath(merged, name, true)
		case "source":
			removePath(merged, name, true)
			for _, p := range source.Paths() {
				if patch.Within(p, name) {
					applyPath(merged, source, p)
				}
			}
			for p := range source.Folders {
				if patch.Within(p, name) {
					applyPath(merged, source, p)
				}
			}
		case "", "edit":
			text, edited := edits[name]
			if choices[name] == "edit" {
				if !edited || conflicts[name] || !patch.IsLineText(name) || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
					return nil, fmt.Errorf("expected edited text for %q", name)
				}
			} else {
				var ok bool
				var err error
				text, ok, err = autoMergeText(ctx, dir, h, name, base, target, source)
				if err != nil {
					return nil, err
				}
				if !ok {
					pending = append(pending, name)
					if !conflicts[name] && patch.IsLineText(name) {
						editable = append(editable, name)
					}
					continue
				}
			}
			sumInput := text
			if patch.IsText(name) {
				sumInput = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
			} else {
				sumInput = base64.StdEncoding.EncodeToString([]byte(text))
			}
			merged.Files[name] = patch.File{Hash: fmt.Sprintf("%x", sha256.Sum256([]byte(sumInput)))}
			texts[name] = text
		default:
			return nil, fmt.Errorf("invalid merge choice for %q", name)
		}
	}
	if len(pending) > 0 {
		return nil, &MergeConflicts{Paths: pending, Editable: editable}
	}
	return texts, nil
}

// Git's diff3 engine handles line endings and overlapping hunks. Unsupported
// paths and unavailable Git installations fall back to explicit resolution.
func autoMergeText(ctx context.Context, dir string, h *patch.History, name string, trees ...patch.Tree) (string, bool, error) {
	if !patch.IsLineText(name) {
		return "", false, nil
	}
	for _, tree := range trees {
		if _, ok := tree.Files[name]; !ok {
			return "", false, nil
		}
	}
	temp, err := os.MkdirTemp(dir, ".diff3-")
	if err != nil {
		return "", false, err
	}
	defer os.RemoveAll(temp)
	paths := []string{"base", "target", "source"}
	for i, t := range trees {
		var b bytes.Buffer
		if err := h.Write(ctx, name, t.Files[name], &b); err != nil {
			return "", false, err
		}
		if !utf8.Valid(b.Bytes()) || bytes.IndexByte(b.Bytes(), 0) >= 0 {
			return "", false, nil
		}
		paths[i] = filepath.Join(temp, paths[i])
		if err := os.WriteFile(paths[i], b.Bytes(), 0600); err != nil {
			return "", false, err
		}
	}
	out, err := exec.CommandContext(ctx, "git", "merge-file", "-p", paths[1], paths[0], paths[2]).Output()
	if ctx.Err() != nil {
		return "", false, ctx.Err()
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) || errors.Is(err, exec.ErrNotFound) {
		return "", false, nil
	}
	return string(out), err == nil, err
}
