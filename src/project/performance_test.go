package project

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ipelmar/bonafile/src/patch"
	"github.com/ipfs/go-cid"
)

func TestNamedStageScansOnlySelectedRegularFiles(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "selected.txt"), []byte("selected\n"), 0600); err != nil {
		t.Fatal(err)
	}
	unrelated := filepath.Join(directory, "unrelated.txt")
	if err := os.WriteFile(unrelated, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(unrelated, 33<<20); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	tree, err := scanStageSource(t.Context(), root, patch.Empty(), []string{"selected.txt"}, false)
	if err != nil || len(tree.Files) != 1 || tree.Files["selected.txt"].Hash == "" {
		t.Fatalf("selected file scan = %+v, %v", tree, err)
	}
	if _, err := scanStageSource(t.Context(), root, patch.Empty(), nil, true); err == nil {
		t.Fatal("full stage unexpectedly accepted an oversized file")
	}
}

func TestNamedStageStillScansParentTypeChanges(t *testing.T) {
	directory := t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "former-file"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"selected.txt", "sibling.txt"} {
		if err := os.WriteFile(filepath.Join(directory, "former-file", name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	index := patch.Empty()
	index.Files["former-file"] = patch.File{Hash: "previous"}
	paths := []string{"former-file/selected.txt"}
	tree, err := scanStageSource(t.Context(), root, index, paths, false)
	if err != nil {
		t.Fatal(err)
	}
	staged, err := selectPaths(index, tree, paths, false)
	if err != nil || staged.Files["former-file/sibling.txt"].Hash == "" || hasFile(staged, "former-file") {
		t.Fatalf("staged type change: %+v, %v", staged, err)
	}
}

type concurrentMaterializeStore struct {
	active  atomic.Int32
	maximum atomic.Int32
}

func (store *concurrentMaterializeStore) CatPath(_ context.Context, identifier, name string, out io.Writer) error {
	if name == "patch_json.json" {
		index := strings.TrimPrefix(identifier, "patch-")
		manifest := fmt.Sprintf(`{"changed_folders":[],"changed_files":{"": [{"sign":"+","new_name":"file-%s.txt","hash":"hash-%s"}]}}`, index, index)
		_, err := io.WriteString(out, manifest)
		return err
	}
	current := store.active.Add(1)
	for previous := store.maximum.Load(); current > previous && !store.maximum.CompareAndSwap(previous, current); previous = store.maximum.Load() {
	}
	defer store.active.Add(-1)
	time.Sleep(10 * time.Millisecond)
	_, err := io.WriteString(out, strings.TrimPrefix(name, "changes/hash-"))
	return err
}

func (*concurrentMaterializeStore) Links(context.Context, string, string) (map[string]string, error) {
	return nil, nil
}

func TestMaterializeFetchesIndependentFilesConcurrently(t *testing.T) {
	store := &concurrentMaterializeStore{}
	history := patch.NewHistory(store)
	identifiers := make([]string, 8)
	for index := range identifiers {
		identifiers[index] = fmt.Sprintf("patch-%02d", index)
	}
	tree, err := history.Load(t.Context(), identifiers)
	if err != nil {
		t.Fatal(err)
	}
	destination := t.TempDir()
	if err := materialize(t.Context(), destination, history, tree, tree.Directories(), tree.Paths()); err != nil {
		t.Fatal(err)
	}
	if maximum := store.maximum.Load(); maximum < 2 {
		t.Fatalf("maximum simultaneous file reads = %d, want more than one", maximum)
	}
	for index := range identifiers {
		name := fmt.Sprintf("file-%02d.txt", index)
		content, err := os.ReadFile(filepath.Join(destination, name))
		if err != nil || string(content) != fmt.Sprintf("%02d.txt", index) {
			t.Fatalf("materialized %s = %q, %v", name, content, err)
		}
	}
}

type countingManifestStore struct{ reads int }

func (store *countingManifestStore) CatPath(ctx context.Context, _, _ string, out io.Writer) error {
	if _, private := privateKeyFrom(ctx); private {
		return fs.ErrPermission
	}
	store.reads++
	_, err := io.WriteString(out, `{"changed_folders":[],"changed_files":{}}`)
	return err
}

func (store *countingManifestStore) Links(context.Context, string, string) (map[string]string, error) {
	return nil, nil
}

func (store *countingManifestStore) AddDirectory(context.Context, string) (string, error) {
	return "", fs.ErrInvalid
}

func TestPublicBrowseCacheDoesNotBypassPrivateReads(t *testing.T) {
	ctx := t.Context()
	identifier, err := (cid.V1Builder{Codec: cid.DagProtobuf, MhType: 0x12}).Sum([]byte("manifest"))
	if err != nil {
		t.Fatal(err)
	}
	store := &countingManifestStore{}
	service, err := New(t.TempDir(), store)
	if err != nil {
		t.Fatal(err)
	}
	refs := []string{identifier.String()}
	for range 2 {
		if _, err := service.Files(ctx, refs); err != nil {
			t.Fatal(err)
		}
	}
	if store.reads != 1 {
		t.Fatalf("browser loaded the same public history %d times", store.reads)
	}
	private := context.WithValue(ctx, privateContextKey{}, privateKey{})
	if _, err := service.Files(private, refs); err == nil {
		t.Fatal("private read reused publicly cached content")
	}
}

func BenchmarkStageSelectionScan(b *testing.B) {
	directory := b.TempDir()
	for index := range 1500 {
		name := fmt.Sprintf("file%04d.txt", index)
		if err := os.WriteFile(filepath.Join(directory, name), []byte("contents\r\n"), 0600); err != nil {
			b.Fatal(err)
		}
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		b.Fatal(err)
	}
	defer root.Close()
	index := patch.Empty()
	for _, all := range []bool{true, false} {
		label := "one-file"
		if all {
			label = "full-worktree"
		}
		b.Run(label, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				if _, err := scanStageSource(b.Context(), root, index, []string{"file0000.txt"}, all); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
