package project

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/ipelmar/bonafile/internal/patch"
)

type Files struct {
	Files       []string
	Directories []string
}

func (s *Service) Files(ctx context.Context, changes []string) (Files, error) {
	t, err := patch.NewHistory(s.store).Load(ctx, changes)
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
	h := patch.NewHistory(s.store)
	t, err := h.Load(ctx, changes)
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
	cid, err := h.BinaryCID(ctx, file)
	return cid, false, err
}

func (s *Service) PatchInfo(ctx context.Context, cid string) (PatchInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	links, err := s.store.Links(ctx, cid, ".")
	if err != nil {
		return PatchInfo{}, err
	}
	if _, exists := links["proposal.json"]; !exists {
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
