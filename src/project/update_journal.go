package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/ipelmar/bonafile/src/patch"
)

const updateJournalName = "pending-update.json"

type journalFile struct {
	Path       string
	BaseHash   string
	TargetHash string
	Edits      []patch.TextEdit
}

type updateJournal struct {
	Version int
	Target  details
	Files   []journalFile
}

func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(directory.Sync(), directory.Close())
}

func saveUpdateJournal(state string, d details, files []fileUpdate, base, target patch.Tree) error {
	if _, err := os.Lstat(filepath.Join(state, updateJournalName)); !os.IsNotExist(err) {
		return fmt.Errorf("pending update must be recovered before updating: %v", err)
	}
	journal := updateJournal{Version: 1, Target: d}
	for _, file := range files {
		name := filepath.ToSlash(file.path)
		journal.Files = append(journal.Files, journalFile{name, base.Files[name].Hash, target.Files[name].Hash, file.edits})
	}
	if err := writeStateFile(state, updateJournalName, journal); err != nil {
		return err
	}
	return syncDirectory(state)
}

func removeUpdateJournal(state string) error {
	if err := os.Remove(filepath.Join(state, updateJournalName)); err != nil {
		return err
	}
	return syncDirectory(state)
}

// Recovery completes the recorded update. Validate all files before writing,
// and retain the journal on any failure so recovery can safely be retried.
func recoverUpdate(state string) error {
	file, err := os.Open(filepath.Join(state, updateJournalName))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var journal updateJournal
	err = json.NewDecoder(io.LimitReader(file, 100<<20)).Decode(&journal)
	err = errors.Join(err, file.Close())
	if err != nil {
		return fmt.Errorf("read update journal: %w", err)
	}
	if journal.Version != 1 || len(journal.Files) > maxInPlaceFiles {
		return errors.New("unsupported update journal")
	}
	root, err := os.OpenRoot(journal.Target.Path)
	if err != nil {
		return err
	}
	defer root.Close()
	opened := make([]*os.File, 0, len(journal.Files))
	defer func() {
		for _, file := range opened {
			file.Close()
		}
	}()
	seen := map[string]bool{}
	for _, entry := range journal.Files {
		name, err := patch.Relative(entry.Path)
		if err != nil || name != entry.Path || seen[name] {
			return errors.New("invalid journal path")
		}
		seen[name] = true
		if err := protectPath(name); err != nil {
			return err
		}
		for parent := filepath.Dir(name); parent != "."; parent = filepath.Dir(parent) {
			info, err := root.Lstat(parent)
			if err != nil || !info.IsDir() {
				return fmt.Errorf("invalid recovery directory %s", parent)
			}
		}
		info, err := root.Lstat(name)
		if err != nil || !info.Mode().IsRegular() || !singleLink(info) || info.Size() > maxInPlaceTextBytes {
			return fmt.Errorf("cannot recover %s", name)
		}
		handle, err := root.OpenFile(name, os.O_RDWR, 0)
		if err != nil {
			return err
		}
		opened = append(opened, handle)
		actual, err := handle.Stat()
		if err != nil || !os.SameFile(actual, info) {
			return fmt.Errorf("file changed during recovery: %s", name)
		}
		data, err := io.ReadAll(io.LimitReader(handle, maxInPlaceTextBytes+1))
		if err != nil {
			return err
		}
		var end int64
		for _, edit := range entry.Edits {
			if edit.Offset < end || edit.Offset > int64(len(data)) || len(edit.Before) != len(edit.After) || len(edit.Before) > len(data)-int(edit.Offset) {
				return errors.New("invalid journal edit")
			}
			end = edit.Offset + int64(len(edit.Before))
			for i, b := range data[edit.Offset:end] {
				if b != edit.Before[i] && b != edit.After[i] {
					return fmt.Errorf("local changes prevent recovery of %s", name)
				}
			}
			copy(data[edit.Offset:end], edit.Before)
		}
		if !matchesTextHash(data, entry.BaseHash) {
			return fmt.Errorf("local changes prevent recovery of %s", name)
		}
		for _, edit := range entry.Edits {
			copy(data[edit.Offset:], edit.After)
		}
		if !matchesTextHash(data, entry.TargetHash) {
			return fmt.Errorf("invalid recovery target for %s", name)
		}
	}
	for i, entry := range journal.Files {
		for _, edit := range entry.Edits {
			if _, err := opened[i].WriteAt(edit.After, edit.Offset); err != nil {
				return err
			}
		}

	}
	if err := syncUpdateFiles(opened); err != nil {
		return err
	}
	if err := writeDetails(state, journal.Target); err != nil {
		return err
	}
	if err := syncDirectory(state); err != nil {
		return err
	}
	return removeUpdateJournal(state)
}

func syncUpdateFiles(files []*os.File) error {
	jobs := make(chan int, len(files))
	for i := range files {
		jobs <- i
	}
	close(jobs)
	failures := make([]error, len(files))
	var workers sync.WaitGroup
	for range min(8, len(files)) {
		workers.Go(func() {
			for i := range jobs {
				failures[i] = files[i].Sync()
			}
		})
	}
	workers.Wait()
	return errors.Join(failures...)
}
