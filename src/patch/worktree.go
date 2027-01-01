package patch

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// Scan excludes ignored untracked paths. Tracked trees keep existing files
// visible even when a new ignore rule matches them.
func Scan(ctx context.Context, root *os.Root, tracked ...Tree) (Tree, error) {
	tree := Empty()
	ignores := newIgnoreWalker(root, tracked)
	if err := ignores.enter(".", ignoreScope{}, false); err != nil {
		return tree, err
	}
	var names []string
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
		names = append(names, name)
		return nil
	})
	if err != nil {
		return Tree{}, err
	}
	return scanFiles(ctx, root, tree, names)
}

var scanBuffers = sync.Pool{New: func() any { return new([32 << 10]byte) }}

type worktreeScanner struct {
	root   *os.Root
	buffer []byte
}

func scanFiles(ctx context.Context, root *os.Root, tree Tree, names []string) (Tree, error) {
	if len(names) == 0 {
		return tree, ctx.Err()
	}
	tree.Files = make(map[string]File, len(names))
	workers := min(runtime.GOMAXPROCS(0), 8, 1+(len(names)-1)/8)
	if workers == 1 {
		buffer := scanBuffers.Get().(*[32 << 10]byte)
		defer scanBuffers.Put(buffer)
		scanner := worktreeScanner{root, buffer[:]}
		for _, name := range names {
			file, err := scanner.file(ctx, name)
			if err != nil {
				return Tree{}, err
			}
			tree.Files[name] = file
		}
		return tree, nil
	}
	files := make([]File, len(names))
	var next atomic.Uint64
	var group sync.WaitGroup
	errs := make([]error, workers)
	for worker := range workers {
		group.Go(func() {
			buffer := scanBuffers.Get().(*[32 << 10]byte)
			defer scanBuffers.Put(buffer)
			scanner := worktreeScanner{root, buffer[:]}
			for {
				index := int(next.Add(1) - 1)
				if index >= len(names) {
					return
				}
				file, err := scanner.file(ctx, names[index])
				if err != nil {
					errs[worker] = err
					return
				}
				files[index] = file
			}
		})
	}
	group.Wait()
	for _, err := range errs {
		if err != nil {
			return Tree{}, err
		}
	}
	for index, name := range names {
		tree.Files[name] = files[index]
	}
	return tree, ctx.Err()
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
		if err := hashWorktreeText(ctx, hash, file, scan.buffer); err != nil {
			return File{}, fmt.Errorf("hash text file %q: %w", name, err)
		}
	} else {
		encoder := base64.NewEncoder(base64.StdEncoding, hash)
		if _, err := io.CopyBuffer(encoder, struct{ io.Reader }{file}, scan.buffer); err != nil {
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
func ScanRegularFiles(ctx context.Context, root *os.Root, names []string, tracked ...Tree) (Tree, bool, error) {
	ignores := newIgnoreWalker(root, tracked)
	if err := ignores.enter(".", ignoreScope{}, false); err != nil {
		return Tree{}, false, err
	}
	selected := make([]string, 0, len(names))
	seen := make(map[string]bool, len(names))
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
		var parents []string
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			parents = append(parents, parent)
		}
		for i := len(parents) - 1; i >= 0; i-- {
			if _, loaded := ignores.scopes[parents[i]]; loaded {
				continue
			}
			excluded, err := ignores.exclude(parents[i], true)
			if err != nil {
				return Tree{}, false, err
			}
			if excluded {
				return Tree{}, false, nil
			}
		}
		excluded, err := ignores.exclude(name, false)
		if err != nil {
			return Tree{}, false, err
		}
		if excluded {
			return Tree{}, false, nil
		}
		info, err := root.Lstat(filepath.FromSlash(name))
		if err != nil || !info.Mode().IsRegular() {
			return Tree{}, false, nil
		}
		if !seen[name] {
			selected = append(selected, name)
			seen[name] = true
		}
	}
	tree, err := scanFiles(ctx, root, Empty(), selected)
	return tree, err == nil, err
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
	return h.CreateFromConcurrent(ctx, stage, before, after, func(name string, out io.Writer) error {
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
	return h.createFrom(ctx, stage, before, after, read, 1)
}

// CreateFromConcurrent allows independent snapshot reads to run in parallel.
// The reader must be safe to call concurrently for different files.
func (h *History) CreateFromConcurrent(ctx context.Context, stage string, before, after Tree, read func(string, io.Writer) error) error {
	return h.createFrom(ctx, stage, before, after, read, min(runtime.GOMAXPROCS(0), 4))
}

func (h *History) createFrom(ctx context.Context, stage string, before, after Tree, read func(string, io.Writer) error, workers int) error {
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
	remaining := len(before.Files)
	for name, file := range after.Files {
		old, exists := before.Files[name]
		if exists {
			remaining--
		}
		if !exists || old.Hash != file.Hash {
			changedFiles = append(changedFiles, name)
		}
	}
	if remaining != 0 {
		for name := range before.Files {
			if _, exists := after.Files[name]; !exists {
				removedFiles = append(removedFiles, name)
			}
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
	// Duplicate full payloads may differ in newline convention. Preserve the
	// last sorted file's bytes, but still verify every source against its scan.
	owners := make(map[string]int)
	for i, name := range changedFiles {
		if _, exists := before.Files[name]; !exists || !IsText(name) {
			owners[payloadName(after.Files[name].Hash, path.Base(name))] = i
		}
	}
	changes := make([]fileChange, len(changedFiles))
	var next atomic.Uint64
	var group sync.WaitGroup
	var failed sync.Once
	var failure error
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	writeFiles := func() {
		for work.Err() == nil {
			i := int(next.Add(1) - 1)
			if i >= len(changedFiles) {
				return
			}
			name := changedFiles[i]
			old, exists := before.Files[name]
			change, err := h.writeChange(work, dir, name, old, after.Files[name], exists, i, owners, read)
			if err != nil {
				failed.Do(func() { failure = fmt.Errorf("create patch for %s: %w", name, err); cancel() })
				return
			}
			changes[i] = change
		}
	}
	for worker := 1; worker < min(len(changedFiles), workers); worker++ {
		group.Go(writeFiles)
	}
	writeFiles()
	group.Wait()
	if failure != nil {
		return failure
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for i, name := range changedFiles {
		folder, _ := split(name)
		m.Files[folder] = append(m.Files[folder], changes[i])
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if len(data) > maxPatchManifestBytes {
		return errors.New("patch manifest exceeds size limit")
	}
	return os.WriteFile(filepath.Join(stage, "patch_json.json"), data, 0600)
}

func (h *History) writeChange(ctx context.Context, dir, name string, old, file File, exists bool, index int, owners map[string]int, read func(string, io.Writer) error) (fileChange, error) {
	base := path.Base(name)
	key := file.Hash
	change := fileChange{Sign: "+", NewName: &base, Hash: &key}
	if exists {
		change.Sign, change.OldName = "?", &base
	}
	if !exists || !IsText(name) {
		payload := payloadName(key, base)
		if owners[payload] != index {
			return change, readVerified(name, file.Hash, io.Discard, read)
		}
		out, err := os.Create(filepath.Join(dir, payload))
		if err != nil {
			return change, err
		}
		return change, errors.Join(readVerified(name, file.Hash, out, read), out.Close())
	}
	previous, err := h.Text(ctx, old)
	if err != nil {
		return change, err
	}
	var next strings.Builder
	next.Grow(min(len(previous), 1<<20))
	if err := readVerifiedText(name, file.Hash, &next, read, true); err != nil {
		return change, err
	}
	delta := makeDelta(normalizeText(previous), next.String())
	if len(delta) > maxPatchPayloadBytes {
		return change, errors.New("text patch exceeds payload size limit")
	}
	digest := sha256.New()
	_, _ = digest.Write([]byte("decommit-text-delta\x00"))
	_, _ = digest.Write([]byte(delta))
	var sum [sha256.Size]byte
	key = hex.EncodeToString(digest.Sum(sum[:0]))
	change.ContentHash = file.Hash
	if _, exists := owners[payloadName(key, base)]; exists {
		return change, errors.New("conflicting full and delta payloads")
	}
	// Equal deltas share a payload. Only the first writer owns the file.
	out, err := os.OpenFile(filepath.Join(dir, payloadName(key, base)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, fs.ErrExist) {
		return change, nil
	}
	if err != nil {
		return change, err
	}
	_, err = out.WriteString(delta)
	return change, errors.Join(err, out.Close())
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
	result := []string{}
	remainingFolders := len(before.Folders)
	for name := range after.Folders {
		if _, ok := before.Folders[name]; ok {
			remainingFolders--
		} else {
			result = append(result, name)
		}
	}
	if remainingFolders != 0 {
		for name := range before.Folders {
			if _, ok := after.Folders[name]; !ok {
				result = append(result, name)
			}
		}
	}
	remainingFiles := len(before.Files)
	for name, file := range after.Files {
		old, ok := before.Files[name]
		if ok {
			remainingFiles--
		}
		if !ok || old.Hash != file.Hash {
			result = append(result, name)
		}
	}
	if remainingFiles != 0 {
		for name := range before.Files {
			if _, ok := after.Files[name]; !ok {
				result = append(result, name)
			}
		}
	}
	slices.Sort(result)
	// A file-to-directory replacement contributes the same path twice.
	return slices.Compact(result)
}
