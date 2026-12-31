package patch

import (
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

func Scan(ctx context.Context, root *os.Root) (Tree, error) {
	tree := Empty()
	scanner := worktreeScanner{root: root}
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
		file, err := scanner.file(ctx, name)
		if err != nil {
			return err
		}
		tree.Files[name] = file
		return nil
	})
	return tree, err
}

type worktreeScanner struct {
	root       *os.Root
	textBuffer []byte
}

func (scan *worktreeScanner) file(ctx context.Context, name string) (File, error) {
	if err := ctx.Err(); err != nil {
		return File{}, err
	}
	file, err := scan.root.Open(filepath.FromSlash(name))
	if err != nil {
		return File{}, err
	}
	defer file.Close()
	hash := sha256.New()
	if IsText(name) {
		if scan.textBuffer == nil {
			scan.textBuffer = make([]byte, 32<<10)
		}
		if err := hashWorktreeText(ctx, hash, file, scan.textBuffer); err != nil {
			return File{}, fmt.Errorf("hash text file %q: %w", name, err)
		}
	} else {
		encoder := base64.NewEncoder(base64.StdEncoding, hash)
		if _, err := io.Copy(encoder, file); err != nil {
			return File{}, err
		}
		if err := encoder.Close(); err != nil {
			return File{}, err
		}
	}
	var digest [sha256.Size]byte
	return File{Hash: hex.EncodeToString(hash.Sum(digest[:0]))}, nil
}

// ScanRegularFiles reads only explicitly selected existing files. A caller
// must fall back to Scan for directories, removals, or type changes.
func ScanRegularFiles(ctx context.Context, root *os.Root, names []string) (Tree, bool, error) {
	scanner := worktreeScanner{root: root}
	tree := Empty()
	checkedParents := make(map[string]bool)
	for _, name := range names {
		relative, err := Relative(name)
		if err != nil || relative != name {
			return Tree{}, false, fmt.Errorf("invalid selected path %q", name)
		}
		for parent := path.Dir(name); parent != "." && !checkedParents[parent]; parent = path.Dir(parent) {
			info, err := root.Lstat(filepath.FromSlash(parent))
			if err != nil || !info.IsDir() {
				return Tree{}, false, nil
			}
			checkedParents[parent] = true
		}
		info, err := root.Lstat(filepath.FromSlash(name))
		if err != nil || !info.Mode().IsRegular() {
			return Tree{}, false, nil
		}
		if _, scanned := tree.Files[name]; !scanned {
			file, err := scanner.file(ctx, name)
			if err != nil {
				return Tree{}, false, err
			}
			tree.Files[name] = file
		}
	}
	return tree, true, nil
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
	var removedFolders, addedFolders []string
	for name := range before.Folders {
		if _, ok := after.Folders[name]; !ok {
			removedFolders = append(removedFolders, name)
		}
	}
	for name := range after.Folders {
		if _, ok := before.Folders[name]; !ok {
			addedFolders = append(addedFolders, name)
		}
	}
	slices.Sort(removedFolders)
	slices.Sort(addedFolders)
	for _, name := range removedFolders {
		m.Folders = append(m.Folders, folderChange{"-", name})
	}
	for _, name := range addedFolders {
		m.Folders = append(m.Folders, folderChange{"+", name})
	}
	var removedFiles, changedFiles []string
	for name := range before.Files {
		if _, exists := after.Files[name]; !exists {
			removedFiles = append(removedFiles, name)
		}
	}
	for name, file := range after.Files {
		if old, exists := before.Files[name]; !exists || old.Hash != file.Hash {
			changedFiles = append(changedFiles, name)
		}
	}
	slices.Sort(removedFiles)
	slices.Sort(changedFiles)
	for _, name := range removedFiles {
		folder, base := split(name)
		if folder != "" {
			if _, ok := after.Folders[folder]; !ok {
				continue
			}
		}
		m.Files[folder] = append(m.Files[folder], fileChange{Sign: "-", OldName: &base})
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, name := range changedFiles {
		if err := ctx.Err(); err != nil {
			return err
		}
		file := after.Files[name]
		old, exists := before.Files[name]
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
			var next strings.Builder
			if err := readVerifiedText(name, file.Hash, &next, read, true); err != nil {
				return err
			}
			delta := makeDelta(normalizeText(previous), next.String())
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
	if IsText(name) {
		return readVerifiedText(name, expected, out, read, false)
	}
	hash := sha256.New()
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
	for name := range after.Files {
		if _, ok := before.Files[name]; !ok {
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
