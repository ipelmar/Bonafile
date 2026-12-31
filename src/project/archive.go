package project

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"path"

	"github.com/ipelmar/bonafile/src/patch"
)

// Archive exports a project snapshot as a ZIP without creating a local
// checkout. File contents are streamed from the patch history into the ZIP.
func (s *Service) Archive(ctx context.Context, changes []string) ([]byte, error) {
	history := s.newHistory(ctx, s.store)
	tree, err := history.Load(ctx, changes)
	if err != nil {
		return nil, err
	}

	var output bytes.Buffer
	archive := zip.NewWriter(&output)
	for _, directory := range tree.Directories() {
		name, err := patch.Relative(directory)
		if err != nil {
			return nil, err
		}
		if err := protectPath(name); err != nil {
			return nil, err
		}
		header := &zip.FileHeader{Name: path.Clean(name) + "/", Method: zip.Deflate}
		header.SetMode(fs.ModeDir | 0755)
		if _, err := archive.CreateHeader(header); err != nil {
			return nil, fmt.Errorf("add directory %s to archive: %w", name, err)
		}
	}
	for _, file := range tree.Paths() {
		name, err := patch.Relative(file)
		if err != nil {
			return nil, err
		}
		if err := protectPath(name); err != nil {
			return nil, err
		}
		entry, err := archive.Create(name)
		if err != nil {
			return nil, fmt.Errorf("add file %s to archive: %w", name, err)
		}
		if err := history.Write(ctx, name, tree.Files[file], entry); err != nil {
			return nil, fmt.Errorf("write file %s to archive: %w", name, err)
		}
	}
	if err := archive.Close(); err != nil {
		return nil, fmt.Errorf("finish project archive: %w", err)
	}
	return output.Bytes(), nil
}
