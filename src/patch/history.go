package patch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"runtime"
	"slices"
	"strings"
	"sync"
)

const (
	minParallelManifestReads     = 4
	maxParallelManifestReads     = 16
	textDeltaLineReplayThreshold = 5
)

// Store is the subset of UnixFS used by Bonafile's patch format.
// Implementations must support concurrent read calls.
type Store interface {
	CatPath(context.Context, string, string, io.Writer) error
	Links(context.Context, string, string) (map[string]string, error)
}

type folderChange struct {
	Sign string `json:"sign"`
	Path string `json:"path"`
}

type fileChange struct {
	Sign        string  `json:"sign"`
	NewName     *string `json:"new_name"`
	OldName     *string `json:"old_name"`
	Hash        *string `json:"hash"`
	ContentHash string  `json:"content_hash,omitempty"`
}

type manifest struct {
	Folders []folderChange          `json:"changed_folders"`
	Files   map[string][]fileChange `json:"changed_files"`
}

type payload struct {
	cid, name      string
	previous       *payload
	count          int
	hasContentHash bool
}

type File struct {
	Hash   string
	latest *payload
}

type Tree struct {
	Folders map[string]struct{}
	Files   map[string]File
}

func Empty() Tree {
	return Tree{Folders: map[string]struct{}{}, Files: map[string]File{}}
}

type History struct {
	store     Store
	manifests map[string]manifest
	links     map[string]map[string]string
	shared    *ManifestCache
	payloads  *historyPayloadCache
}

// A History reuses manifests and directory listings within one operation.
func NewHistory(store Store) *History {
	return NewHistoryWithCache(store, nil)
}

func NewHistoryWithCache(store Store, cache *ManifestCache) *History {
	return &History{
		store: store, manifests: map[string]manifest{}, links: map[string]map[string]string{},
		shared: cache, payloads: &historyPayloadCache{},
	}
}

// NewReader returns an independent history reader for concurrent file reads.
// Readers share bounded caches, but keep their traversal maps private.
func (h *History) NewReader() *History {
	reader := NewHistoryWithCache(h.store, h.shared)
	reader.payloads = h.payloads
	return reader
}

func Read(ctx context.Context, store Store, cid, name string, limit int) ([]byte, error) {
	var out bytes.Buffer
	err := store.CatPath(ctx, cid, name, &limitedBuffer{destination: &out, remaining: limit})
	return out.Bytes(), err
}

type limitedBuffer struct {
	destination io.Writer
	remaining   int
}

func (b *limitedBuffer) Write(data []byte) (int, error) {
	if len(data) > b.remaining {
		return 0, errors.New("IPFS object exceeds size limit")
	}
	n, err := b.destination.Write(data)
	b.remaining -= n
	return n, err
}

func (b *limitedBuffer) WriteString(data string) (int, error) {
	if len(data) > b.remaining {
		return 0, errors.New("IPFS object exceeds size limit")
	}
	n, err := io.WriteString(b.destination, data)
	b.remaining -= n
	return n, err
}

func (h *History) Load(ctx context.Context, cids []string) (Tree, error) {
	tree := Empty()
	if err := h.replay(ctx, tree, cids); err != nil {
		return Tree{}, err
	}
	return tree, nil
}

func (h *History) Replay(ctx context.Context, base Tree, cids []string) (Tree, error) {
	tree := Tree{Folders: maps.Clone(base.Folders), Files: maps.Clone(base.Files)}
	if err := h.replay(ctx, tree, cids); err != nil {
		return Tree{}, err
	}
	return tree, nil
}

func (h *History) replay(ctx context.Context, tree Tree, cids []string) error {
	for start := 0; start < len(cids); start += maxParallelManifestReads {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := min(start+maxParallelManifestReads, len(cids))
		batch := cids[start:end]
		manifests := make([]manifest, len(batch))
		failures := make([]error, len(batch))
		var pending []int
		for index, cid := range batch {
			if cached, ok := h.manifests[cid]; ok {
				manifests[index] = cached
				continue
			}
			if cached, ok := h.shared.get(cid); ok {
				manifests[index] = cached
				h.manifests[cid] = cached
				continue
			}
			pending = append(pending, index)
		}
		if len(pending) == 1 {
			index := pending[0]
			manifests[index], failures[index] = h.readManifest(ctx, batch[index])
		} else if len(pending) > 1 {
			var readers sync.WaitGroup
			workerCount := min(len(pending), max(minParallelManifestReads, min(runtime.GOMAXPROCS(0), maxParallelManifestReads)))
			jobs := make(chan int)
			for range workerCount {
				readers.Add(1)
				go func() {
					defer readers.Done()
					for index := range jobs {
						reader := h.NewReader()
						manifests[index], failures[index] = reader.readManifest(ctx, batch[index])
					}
				}()
			}
			for _, index := range pending {
				jobs <- index
			}
			close(jobs)
			readers.Wait()
		}
		for index, cid := range batch {
			if failures[index] != nil {
				return failures[index]
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			m := manifests[index]
			h.manifests[cid] = m
			if err := tree.apply(cid, m); err != nil {
				return fmt.Errorf("interpret patch %s: %w", cid, err)
			}
		}
	}
	return nil
}

func (h *History) readManifest(ctx context.Context, cid string) (manifest, error) {
	if m, ok := h.manifests[cid]; ok {
		return m, nil
	}
	if m, ok := h.shared.get(cid); ok {
		h.manifests[cid] = m
		return m, nil
	}
	raw, err := Read(ctx, h.store, cid, "patch_json.json", maxPatchManifestBytes)
	if err != nil {
		return manifest{}, fmt.Errorf("load patch %s: %w", cid, err)
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return manifest{}, fmt.Errorf("decode patch %s: %w", cid, err)
	}
	if m.Files == nil || m.Folders == nil {
		return manifest{}, fmt.Errorf("patch %s is missing its manifest fields", cid)
	}
	h.manifests[cid] = m
	h.shared.put(cid, m, len(raw))
	return m, nil
}

// Relative accepts both Unix and Windows separators from legacy manifests.
func Relative(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if name == "" || name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, ":\x00") {
		return "", fmt.Errorf("invalid project path %q", name)
	}
	return name, nil
}

func Name(name string) error {
	if _, err := Relative(name); err != nil || strings.ContainsAny(name, "/\\") {
		return fmt.Errorf("invalid name %q", name)
	}
	return nil
}

func (t Tree) apply(cid string, m manifest) error {
	for _, folder := range m.Folders {
		if folder.Path == "" && (folder.Sign == "?" || folder.Sign == "/") {
			continue
		}
		name, err := Relative(folder.Path)
		if err != nil {
			return err
		}
		switch folder.Sign {
		case "-":
			maps.DeleteFunc(t.Folders, func(p string, _ struct{}) bool { return Within(p, name) })
			maps.DeleteFunc(t.Files, func(p string, _ File) bool { return Within(p, name) })
		case "+":
			t.Folders[name] = struct{}{}
		case "/", "?":
		default:
			return fmt.Errorf("unknown folder change %q", folder.Sign)
		}
	}
	for folder, changes := range m.Files {
		if folder != "" {
			var err error
			folder, err = Relative(folder)
			if err != nil {
				return err
			}
		}
		for _, change := range changes {
			if err := t.applyFile(cid, folder, change); err != nil {
				return err
			}
		}
	}
	return nil
}

func Within(name, folder string) bool {
	return name == folder || strings.HasPrefix(name, folder+"/")
}

func (t Tree) applyFile(cid, folder string, c fileChange) error {
	switch c.Sign {
	case "-":
		if c.OldName == nil || Name(*c.OldName) != nil {
			return errors.New("invalid removed filename")
		}
		delete(t.Files, path.Join(folder, *c.OldName))
	case "+", "?":
		if c.NewName == nil || Name(*c.NewName) != nil || c.Hash == nil || Name(*c.Hash) != nil {
			return errors.New("invalid file change")
		}
		name := path.Join(folder, *c.NewName)
		hash := *c.Hash
		if c.ContentHash != "" {
			hash = c.ContentHash
		}
		part := &payload{cid: cid, name: payloadName(*c.Hash, *c.NewName), count: 1, hasContentHash: c.ContentHash != ""}
		if c.Sign == "?" && IsText(name) {
			old, ok := t.Files[name]
			if !ok {
				return fmt.Errorf("text change has no base file: %q", name)
			}
			part.previous = old.latest
			if old.latest != nil {
				part.count += old.latest.count
			}
		}
		t.Files[name] = File{Hash: hash, latest: part}
	case "/":
	default:
		return fmt.Errorf("unknown file change %q", c.Sign)
	}
	return nil
}

func payloadName(hash, name string) string {
	ext := path.Ext(name)
	if ext == "" {
		ext = "." + name
	}
	return hash + ext
}

func (h *History) Text(ctx context.Context, file File) (string, error) {
	if file.latest == nil {
		return "", nil
	}
	var inline [1]*payload
	parts := inline[:]
	if file.latest.count > len(parts) {
		parts = make([]*payload, file.latest.count)
	}
	for part := file.latest; part != nil; part = part.previous {
		parts[part.count-1] = part
	}
	initial, err := h.readPayload(ctx, parts[0])
	if err != nil {
		return "", err
	}
	return h.replayText(ctx, initial, parts[1:])
}

func (h *History) replayText(ctx context.Context, content string, parts []*payload) (string, error) {
	if len(parts) == 0 {
		return content, nil
	}
	content = normalizeText(content)
	var err error
	if len(parts)+1 >= textDeltaLineReplayThreshold && strings.Count(content, "\n") < 500_000 {
		lines := splitLines(content)
		for _, part := range parts {
			data, err := h.readPayload(ctx, part)
			if err != nil {
				return "", err
			}
			lines, err = applyDeltaLines(lines, normalizeText(data))
			if err != nil {
				return "", fmt.Errorf("apply text patch %s: %w", part.cid, err)
			}
		}
		return strings.Join(lines, ""), nil
	}
	for _, part := range parts {
		content, err = h.applyTextPayload(ctx, part, content)
		if err != nil {
			return "", err
		}
	}
	return content, nil
}

// HasContentHash distinguishes the explicit content hash from legacy
// manifests, whose hash can identify either a delta or its result.
func (file File) HasContentHash() bool {
	return file.latest != nil && file.latest.hasContentHash
}

// TextAfter applies only the payloads added after base to a verified local copy.
func (h *History) TextAfter(ctx context.Context, name string, base, target File, current string) (string, bool, error) {
	if !IsText(name) || base.latest == nil {
		return "", false, nil
	}
	var parts []*payload
	part := target.latest
	for part != nil && part != base.latest {
		parts = append(parts, part)
		part = part.previous
	}
	if part == nil {
		return "", false, nil
	}
	slices.Reverse(parts)
	text, err := h.replayText(ctx, current, parts)
	return text, true, err
}

func (h *History) applyTextPayload(ctx context.Context, part *payload, before string) (string, error) {
	data, err := h.readPayload(ctx, part)
	if err != nil {
		return "", err
	}
	content, err := applyDelta(before, normalizeText(data))
	if err != nil {
		return "", fmt.Errorf("apply text patch %s: %w", part.cid, err)
	}
	return content, nil
}

func (h *History) BinaryCID(ctx context.Context, file File) (string, error) {
	part := file.latest
	if part == nil {
		return "", errors.New("file has no patch payload")
	}
	links, ok := h.links[part.cid]
	if !ok {
		var err error
		links, err = h.store.Links(ctx, part.cid, "changes")
		if err != nil {
			return "", err
		}
		h.links[part.cid] = links
	}
	if cid := links[part.name]; cid != "" {
		return cid, nil
	}
	return "", fmt.Errorf("payload %q is missing from patch %s", part.name, part.cid)
}

func (h *History) Write(ctx context.Context, name string, file File, out io.Writer) error {
	if IsText(name) {
		text, err := h.Text(ctx, file)
		if err != nil {
			return err
		}
		_, err = io.WriteString(out, text)
		return err
	}
	part := file.latest
	if part == nil {
		return errors.New("file has no patch payload")
	}
	return h.store.CatPath(ctx, part.cid, "changes/"+part.name, out)
}

// HistoryEntries counts the directories and payload references retained by a tree.
func (t Tree) HistoryEntries() int {
	count := len(t.Folders)
	for _, file := range t.Files {
		if file.latest != nil {
			count += file.latest.count
		} else {
			count++
		}
	}
	return count
}

func (t Tree) Paths() []string {
	return slices.Sorted(maps.Keys(t.Files))
}

func (t Tree) Directories() []string {
	return slices.Sorted(maps.Keys(t.Folders))
}

// WithDraft applies a saved local manifest for comparisons without publishing it.
func (t Tree) WithDraft(r io.Reader) (Tree, error) {
	var m manifest
	if err := json.NewDecoder(io.LimitReader(r, maxPatchManifestBytes)).Decode(&m); err != nil {
		return Tree{}, err
	}
	next := Tree{Folders: maps.Clone(t.Folders), Files: maps.Clone(t.Files)}
	return next, next.apply("", m)
}
