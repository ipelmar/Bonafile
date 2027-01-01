package patch

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Scan excludes ignored untracked paths. Tracked trees keep existing files
// visible even when a new ignore rule matches them.
func Scan(ctx context.Context, root *os.Root, tracked ...Tree) (Tree, error) {
	tree := Empty()
	ignores := newIgnoreWalker(root, tracked)
	if err := ignores.enter(".", ignoreScope{}, false); err != nil {
		return tree, err
	}
	err := fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if strings.EqualFold(entry.Name(), ".git") || strings.EqualFold(entry.Name(), ".patches") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		excluded, err := ignores.exclude(name, entry.IsDir())
		if err != nil {
			return err
		}
		if excluded {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if _, err := Relative(name); err != nil || strings.Contains(name, "\\") {
			return fmt.Errorf("unsupported local path %q", name)
		}
		if entry.IsDir() {
			tree.Folders[name] = struct{}{}
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("unsupported file type: %s", name)
		}
		file, err := root.Open(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		defer file.Close()
		hash := sha256.New()
		if IsText(name) {
			data, err := io.ReadAll(io.LimitReader(file, maxTextFileBytes+1))
			if err != nil {
				return err
			}
			if len(data) > maxTextFileBytes {
				return fmt.Errorf("text file %q exceeds 32 MiB", name)
			}
			io.WriteString(hash, normalizeText(string(data)))
		} else {
			encoder := base64.NewEncoder(base64.StdEncoding, hash)
			if _, err := io.Copy(encoder, file); err != nil {
				return err
			}
			if err := encoder.Close(); err != nil {
				return err
			}
		}
		tree.Files[name] = File{Hash: hex.EncodeToString(hash.Sum(nil))}
		return nil
	})
	return tree, err
}

func Equal(left, right Tree) bool {
	if len(left.Folders) != len(right.Folders) || len(left.Files) != len(right.Files) {
		return false
	}
	for name := range left.Folders {
		if _, ok := right.Folders[name]; !ok {
			return false
		}
	}
	for name, file := range left.Files {
		if other, ok := right.Files[name]; !ok || file.Hash != other.Hash {
			return false
		}
	}
	return true
}

// Create writes a legacy patch directory. Directory and file order is stable.
func (h *History) Create(ctx context.Context, stage string, root *os.Root, before, after Tree) error {
	return h.CreateFrom(ctx, stage, before, after, func(name string, out io.Writer) error {
		in, err := root.Open(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(out, in)
		return err
	})
}

// CreateFrom writes a patch from a snapshot reader, which may be the worktree
// or a saved index. Readers are called only for added or modified files.
func (h *History) CreateFrom(ctx context.Context, stage string, before, after Tree, read func(string, io.Writer) error) error {
	dir := filepath.Join(stage, "changes")
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	m := manifest{Folders: []folderChange{}, Files: map[string][]fileChange{}}
	for _, name := range before.Directories() {
		if _, ok := after.Folders[name]; !ok {
			m.Folders = append(m.Folders, folderChange{"-", name})
		}
	}
	for _, name := range after.Directories() {
		if _, ok := before.Folders[name]; !ok {
			m.Folders = append(m.Folders, folderChange{"+", name})
		}
	}
	for _, name := range before.Paths() {
		if _, ok := after.Files[name]; ok {
			continue
		}
		folder, base := split(name)
		if folder != "" {
			if _, ok := after.Folders[folder]; !ok {
				continue
			}
		}
		m.Files[folder] = append(m.Files[folder], fileChange{Sign: "-", OldName: &base})
	}
	for _, name := range after.Paths() {
		if err := ctx.Err(); err != nil {
			return err
		}
		file := after.Files[name]
		old, exists := before.Files[name]
		if exists && old.Hash == file.Hash {
			continue
		}
		folder, base := split(name)
		key := file.Hash
		change := fileChange{Sign: "+", NewName: &base, Hash: &key}
		if exists {
			change.Sign, change.OldName = "?", &base
		}
		if exists && IsText(name) {
			previous, err := h.Text(ctx, old)
			if err != nil {
				return err
			}
			var next bytes.Buffer
			if err := readVerified(name, file.Hash, &next, read); err != nil {
				return err
			}
			delta := makeDelta(normalizeText(previous), normalizeText(next.String()))
			// Two files can reach the same content through different deltas.
			// Keep this persisted key namespace stable for existing patch data.
			sum := sha256.Sum256([]byte("decommit-text-delta\x00" + delta))
			key = hex.EncodeToString(sum[:])
			change.ContentHash = file.Hash
			if err := os.WriteFile(filepath.Join(dir, payloadName(key, base)), []byte(delta), 0600); err != nil {
				return err
			}
		} else {
			out, err := os.Create(filepath.Join(dir, payloadName(key, base)))
			if err != nil {
				return err
			}
			readErr := readVerified(name, file.Hash, out, read)
			closeErr := out.Close()
			if readErr != nil {
				return readErr
			}
			if closeErr != nil {
				return closeErr
			}
		}
		m.Files[folder] = append(m.Files[folder], change)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(stage, "patch_json.json"), data, 0600)
}

// Verify payloads against the scan so an edit racing with staging cannot
// leave a manifest that describes different bytes from its stored payload.
func readVerified(name, expected string, out io.Writer, read func(string, io.Writer) error) error {
	hash := sha256.New()
	if IsText(name) {
		var data bytes.Buffer
		if err := read(name, &limitedBuffer{destination: &data, remaining: maxTextFileBytes}); err != nil {
			return err
		}
		io.WriteString(hash, normalizeText(data.String()))
		if hex.EncodeToString(hash.Sum(nil)) != expected {
			return fmt.Errorf("%q changed while reading its snapshot; retry", name)
		}
		_, err := data.WriteTo(out)
		return err
	}
	encoded := base64.NewEncoder(base64.StdEncoding, hash)
	if err := read(name, io.MultiWriter(out, encoded)); err != nil {
		return err
	}
	if err := encoded.Close(); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != expected {
		return fmt.Errorf("%q changed while reading its snapshot; retry", name)
	}
	return nil
}

func split(name string) (string, string) {
	folder, base := path.Split(name)
	return strings.TrimSuffix(folder, "/"), base
}

// Changed returns paths whose kind or contents differ.
func Changed(before, after Tree) []string {
	changed := map[string]bool{}
	for name := range before.Folders {
		if _, ok := after.Folders[name]; !ok {
			changed[name] = true
		}
	}
	for name := range after.Folders {
		if _, ok := before.Folders[name]; !ok {
			changed[name] = true
		}
	}
	for name, file := range before.Files {
		if other, ok := after.Files[name]; !ok || other.Hash != file.Hash {
			changed[name] = true
		}
	}
	for name, file := range after.Files {
		if other, ok := before.Files[name]; !ok || other.Hash != file.Hash {
			changed[name] = true
		}
	}
	result := make([]string, 0, len(changed))
	for name := range changed {
		result = append(result, name)
	}
	slices.Sort(result)
	return result
}
