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
	"slices"
	"strings"
)

// Store is the subset of UnixFS used by Bonafile's patch format.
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
	cid, name string
}

type File struct {
	Hash  string
	parts []payload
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
}

// A History reuses manifests and directory listings within one operation.
func NewHistory(store Store) *History {
	return &History{store: store, manifests: map[string]manifest{}, links: map[string]map[string]string{}}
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

func (h *History) Load(ctx context.Context, cids []string) (Tree, error) {
	return h.Replay(ctx, Empty(), cids)
}

func (h *History) Replay(ctx context.Context, base Tree, cids []string) (Tree, error) {
	tree := Tree{Folders: maps.Clone(base.Folders), Files: maps.Clone(base.Files)}
	for _, cid := range cids {
		m, ok := h.manifests[cid]
		if !ok {
			raw, err := Read(ctx, h.store, cid, "patch_json.json", maxPatchManifestBytes)
			if err != nil {
				return Tree{}, fmt.Errorf("load patch %s: %w", cid, err)
			}
			if err := json.Unmarshal(raw, &m); err != nil {
				return Tree{}, fmt.Errorf("decode patch %s: %w", cid, err)
			}
			if m.Files == nil || m.Folders == nil {
				return Tree{}, fmt.Errorf("patch %s is missing its manifest fields", cid)
			}
			h.manifests[cid] = m
		}
		if err := tree.apply(cid, m); err != nil {
			return Tree{}, fmt.Errorf("interpret patch %s: %w", cid, err)
		}
	}
	return tree, nil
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
		part := payload{cid: cid, name: payloadName(*c.Hash, *c.NewName)}
		next := File{Hash: hash, parts: []payload{part}}
		if c.Sign == "?" && IsText(name) {
			old, ok := t.Files[name]
			if !ok {
				return fmt.Errorf("text change has no base file: %q", name)
			}
			next.parts = append(slices.Clone(old.parts), part)
		}
		t.Files[name] = next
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
	content := ""
	for i, part := range file.parts {
		data, err := Read(ctx, h.store, part.cid, "changes/"+part.name, maxPatchPayloadBytes)
		if err != nil {
			return "", err
		}
		if i == 0 {
			content = string(data)
		} else {
			content, err = applyDelta(normalizeText(content), normalizeText(string(data)))
			if err != nil {
				return "", fmt.Errorf("apply text patch %s: %w", part.cid, err)
			}
		}
	}
	return content, nil
}

func (h *History) BinaryCID(ctx context.Context, file File) (string, error) {
	part := file.parts[len(file.parts)-1]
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
	part := file.parts[len(file.parts)-1]
	return h.store.CatPath(ctx, part.cid, "changes/"+part.name, out)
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
