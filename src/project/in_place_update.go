package project

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/ipelmar/bonafile/src/patch"
)

// Bound open descriptors, worker scratch space and the in-memory undo log.
// Larger updates use the staged checkout transaction.
const (
	maxInPlaceFiles     = 512
	maxInPlaceTextBytes = 8 << 20
)

type fileUpdate struct {
	path    string
	file    *os.File
	info    os.FileInfo
	edits   []patch.TextEdit
	applied int
}

func (s *Service) applyInPlaceTextChanges(ctx context.Context, stateDir string, d details, history *patch.History, base, target patch.Tree, paths []string) (bool, error) {
	if len(paths) == 0 || len(paths) > maxInPlaceFiles {
		return false, nil
	}
	for _, name := range paths {
		if !patch.IsText(name) || !target.Files[name].HasContentHash() || len(base.Files[name].Hash) != sha256.Size*2 || len(target.Files[name].Hash) != sha256.Size*2 {
			return false, nil
		}
		if _, ok := base.Folders[name]; ok {
			return false, nil
		}
		if _, ok := target.Folders[name]; ok {
			return false, nil
		}
		if err := protectPath(name); err != nil {
			return false, err
		}
	}
	workspace, err := s.resolveWorkspace(d.Path)
	if err != nil {
		return false, err
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return false, err
	}
	defer root.Close()
	parents := map[string]bool{".": true}
	for _, name := range paths {
		for dir := filepath.Dir(filepath.FromSlash(name)); !parents[dir]; dir = filepath.Dir(dir) {
			info, err := root.Lstat(dir)
			if err != nil || !info.IsDir() {
				return false, nil
			}
			parents[dir] = true
		}
	}
	files := make([]fileUpdate, len(paths))
	closeFiles := func() error {
		var failures error
		for i := range files {
			if files[i].file != nil {
				failures = errors.Join(failures, files[i].file.Close())
				files[i].file = nil
			}
		}
		return failures
	}
	defer closeFiles()
	failures := make([]error, len(paths))
	var workers sync.WaitGroup
	jobs := make(chan int, len(paths))
	for i := range paths {
		jobs <- i
	}
	close(jobs)
	for range min(len(paths), runtime.GOMAXPROCS(0), 8) {
		workers.Go(func() {
			reader := history.NewReader()
			var scratch []byte
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				name := paths[i]
				files[i].path = filepath.FromSlash(name)
				failures[i] = files[i].prepare(ctx, root, reader, name, base.Files[name], target.Files[name], &scratch)
				if failures[i] != nil || len(files[i].edits) == 0 {
					return
				}
			}
		})
	}
	workers.Wait()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	for i := range files {
		if failures[i] != nil {
			return false, failures[i]
		}
		if len(files[i].edits) == 0 {
			return false, nil
		}
	}
	settings, err := s.Settings()
	if err != nil {
		return true, err
	}
	durable := settings.RecoverInterruptedUpdates
	if durable {
		if err := saveUpdateJournal(stateDir, d, files, base, target); err != nil {
			return true, fmt.Errorf("save updated project state journal: %w", err)
		}
	}
	rollback := func(cause error) (bool, error) {
		complete := true
		for i := len(files) - 1; i >= 0; i-- {
			if err := files[i].restore(root, durable); err != nil {
				complete = false
				cause = errors.Join(cause, fmt.Errorf("restore %s: %w", files[i].path, err))
			}
		}
		if complete && durable {
			cause = errors.Join(cause, removeUpdateJournal(stateDir))
		}
		return true, cause
	}
	var check []byte
	for i := range files {
		file := &files[i]
		info, err := root.Lstat(file.path)
		if err != nil || !sameSnapshot(info, file.info) || !singleLink(info) {
			return rollback(fmt.Errorf("%s changed during update; retry", file.path))
		}
		for _, edit := range file.edits {
			if err := ctx.Err(); err != nil {
				return rollback(err)
			}
			if cap(check) < len(edit.Before) {
				check = make([]byte, len(edit.Before))
			}
			check = check[:len(edit.Before)]
			if _, err := file.file.ReadAt(check, edit.Offset); err != nil || !bytes.Equal(check, edit.Before) {
				return rollback(fmt.Errorf("%s changed during update; retry", file.path))
			}
			n, err := file.file.WriteAt(edit.After, edit.Offset)
			if n > 0 {
				file.edits[file.applied].Before = edit.Before[:n]
				file.edits[file.applied].After = edit.After[:n]
				file.applied++
			}
			if err != nil {
				return rollback(fmt.Errorf("update %s: %w", file.path, err))
			}
		}
	}
	if durable {
		handles := make([]*os.File, len(files))
		for i := range files {
			handles[i] = files[i].file
		}
		if err := syncUpdateFiles(handles); err != nil {
			return rollback(err)
		}
	}
	if err := closeFiles(); err != nil {
		return rollback(err)
	}
	if err := ctx.Err(); err != nil {
		return rollback(err)
	}
	if err := writeDetails(stateDir, d); err != nil {
		return rollback(fmt.Errorf("save updated project state: %w", err))
	}
	if !durable {
		return true, nil
	}
	if err := syncDirectory(stateDir); err != nil {
		return true, err
	}
	return true, removeUpdateJournal(stateDir)
}

func sameSnapshot(a, b os.FileInfo) bool {
	return a.Mode().IsRegular() && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func matchesTextHash(data []byte, expected string) bool {
	sum := sha256.Sum256(data)
	var encoded [sha256.Size * 2]byte
	hex.Encode(encoded[:], sum[:])
	return string(encoded[:]) == expected
}

func (update *fileUpdate) prepare(ctx context.Context, root *os.Root, reader *patch.History, name string, base, target patch.File, scratch *[]byte) error {
	info, err := root.Lstat(update.path)
	if err != nil || !info.Mode().IsRegular() || !singleLink(info) || info.Size() > maxInPlaceTextBytes {
		return nil
	}
	update.file, err = root.OpenFile(update.path, os.O_RDWR, 0)
	if err != nil {
		return nil
	}
	update.info, err = update.file.Stat()
	if err != nil || !sameSnapshot(update.info, info) {
		return nil
	}
	if int64(cap(*scratch)) < info.Size() {
		*scratch = make([]byte, info.Size())
	}
	data := (*scratch)[:info.Size()]
	if _, err := io.ReadFull(update.file, data); err != nil {
		return err
	}
	if bytes.IndexByte(data, '\r') >= 0 || !matchesTextHash(data, base.Hash) {
		return nil
	}
	edits, ok, err := reader.PlanTextEdits(ctx, name, base, target, data)
	if err != nil || !ok {
		return err
	}
	if !matchesTextHash(data, target.Hash) {
		return fmt.Errorf("incorrect target hash for %s", name)
	}
	update.edits = edits
	return nil
}

func (update *fileUpdate) restore(root *os.Root, durable bool) (result error) {
	if update.applied == 0 {
		return nil
	}
	file := update.file
	if file == nil {
		var err error
		file, err = root.OpenFile(update.path, os.O_RDWR, 0)
		if err != nil {
			return err
		}
		defer func() { result = errors.Join(result, file.Close()) }()
	}
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(info, update.info) || !singleLink(info) {
		return errors.New("file replaced or linked during rollback")
	}
	for i := update.applied - 1; i >= 0; i-- {
		edit := update.edits[i]
		current := make([]byte, len(edit.After))
		if _, err := file.ReadAt(current, edit.Offset); err != nil {
			return errors.Join(result, err)
		}
		if !bytes.Equal(current, edit.After) {
			result = errors.Join(result, errors.New("concurrent edit during rollback"))
			continue
		}
		_, err := file.WriteAt(edit.Before, edit.Offset)
		result = errors.Join(result, err)
	}
	if durable {
		return errors.Join(result, file.Sync())
	}
	return result
}
