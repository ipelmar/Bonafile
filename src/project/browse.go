package project

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/ipelmar/bonafile/src/patch"
)

const patchInfoTimeout = 5 * time.Second

type Files struct {
	Files       []string
	Directories []string
}

func (s *Service) Files(ctx context.Context, changes []string) (Files, error) {
	t, err := s.loadBrowseTree(ctx, s.newHistory(ctx, s.store), changes)
	if err != nil {
		return Files{}, err
	}
	dirs := append([]string{}, t.Directories()...)
	files := append(append([]string{}, t.Paths()...), dirs...)
	slices.Sort(files)
	return Files{Files: files, Directories: dirs}, nil
}

func (s *Service) File(ctx context.Context, name string, changes []string) (string, bool, error) {
	name, err := patch.Relative(name)
	if err != nil {
		return "", false, err
	}
	h := s.newHistory(ctx, s.store)
	t, err := s.loadBrowseTree(ctx, h, changes)
	if err != nil {
		return "", false, err
	}
	file, ok := t.Files[name]
	if !ok {
		return "", false, fs.ErrNotExist
	}
	if patch.IsText(name) {
		text, err := h.Text(ctx, file)
		return text, true, err
	}
	if _, private := privateKeyFrom(ctx); private {
		var data bytes.Buffer
		if err := h.Write(ctx, name, file, &data); err != nil {
			return "", false, err
		}
		if utf8.Valid(data.Bytes()) && bytes.IndexByte(data.Bytes(), 0) < 0 {
			return data.String(), true, nil
		}
		return "", false, errors.New("use Bonafile file preview or download for private binary files")
	}
	cid, err := h.BinaryCID(ctx, file)
	return cid, false, err
}

// FileBytes returns a file's reconstructed bytes for browser previews. It keeps
// the persisted text/binary patch format intact while allowing the UI to
// preview text-like files (such as Markdown) that older versions stored as
// binary objects.
func (s *Service) FileBytes(ctx context.Context, name string, changes []string) ([]byte, error) {
	name, err := patch.Relative(name)
	if err != nil {
		return nil, err
	}
	h := s.newHistory(ctx, s.store)
	t, err := s.loadBrowseTree(ctx, h, changes)
	if err != nil {
		return nil, err
	}
	file, ok := t.Files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	var content bytes.Buffer
	if err := h.Write(ctx, name, file, &content); err != nil {
		return nil, err
	}
	return content.Bytes(), nil
}

func (s *Service) PatchInfo(ctx context.Context, cid string) (PatchInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, patchInfoTimeout)
	defer cancel()
	links, err := s.store.Links(ctx, cid, ".")
	if err != nil {
		return PatchInfo{}, err
	}
	if links["proposal.json"] == "" {
		return PatchInfo{}, nil
	}
	content, err := patch.Read(ctx, s.store, cid, "proposal.json", 64<<10)
	if err != nil {
		return PatchInfo{}, err
	}
	var info PatchInfo
	err = json.Unmarshal(content, &info)
	return info, err
}

func writePatchInfo(dir string, info PatchInfo) error {
	data, err := json.Marshal(info)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "proposal.json"), data, 0600)
}
