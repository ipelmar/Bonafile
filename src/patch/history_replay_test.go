package patch

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type countedPatchStore struct {
	mutex    sync.Mutex
	payloads map[string]string
	reads    map[string]int
}

func (store *countedPatchStore) CatPath(_ context.Context, cid, name string, out io.Writer) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	key := cid + "/" + name
	content, ok := store.payloads[key]
	if !ok {
		return fs.ErrNotExist
	}
	store.reads[key]++
	_, err := io.WriteString(out, content)
	return err
}

func (*countedPatchStore) Links(context.Context, string, string) (map[string]string, error) {
	return nil, nil
}

type concurrentHistoryStore struct {
	payloads map[string]string
	active   atomic.Int32
	maximum  atomic.Int32
}

func (store *concurrentHistoryStore) CatPath(_ context.Context, cid, name string, out io.Writer) error {
	if name == "patch_json.json" {
		current := store.active.Add(1)
		for previous := store.maximum.Load(); current > previous && !store.maximum.CompareAndSwap(previous, current); previous = store.maximum.Load() {
		}
		defer store.active.Add(-1)
		time.Sleep(10 * time.Millisecond)
	}
	content, ok := store.payloads[cid+"/"+name]
	if !ok {
		return fs.ErrNotExist
	}
	_, err := io.WriteString(out, content)
	return err
}

func (*concurrentHistoryStore) Links(context.Context, string, string) (map[string]string, error) {
	return nil, nil
}

func TestHistoryLoadsManifestBatchConcurrentlyAndAppliesInOrder(t *testing.T) {
	store := &concurrentHistoryStore{payloads: map[string]string{
		"base/patch_json.json":      `{"changed_folders":[],"changed_files":{"":[{"sign":"+","new_name":"file.txt","hash":"base"}]}}`,
		"second/patch_json.json":    `{"changed_folders":[],"changed_files":{"":[{"sign":"?","new_name":"file.txt","hash":"second"}]}}`,
		"third/patch_json.json":     `{"changed_folders":[],"changed_files":{"":[{"sign":"?","new_name":"file.txt","hash":"third"}]}}`,
		"base/changes/base.txt":     "start\n",
		"second/changes/second.txt": "@@ -1 +1 @@\n-start\n+middle\n",
		"third/changes/third.txt":   "@@ -1 +1 @@\n-middle\n+finish\n",
	}}
	history := NewHistory(store)
	tree, err := history.Load(t.Context(), []string{"base", "second", "third"})
	if err != nil {
		t.Fatal(err)
	}
	content, err := history.Text(t.Context(), tree.Files["file.txt"])
	if err != nil || content != "finish\n" {
		t.Fatalf("replayed content = %q, %v", content, err)
	}
	if maximum := store.maximum.Load(); maximum < 2 {
		t.Fatalf("maximum simultaneous manifest reads = %d, want more than one", maximum)
	}
}

func TestHistoryBlameReusesEarlierDeltas(t *testing.T) {
	store := &countedPatchStore{payloads: map[string]string{}, reads: map[string]int{}}
	refs := []string{"base", "second", "third"}
	for index, ref := range refs {
		sign := "+"
		if index > 0 {
			sign = "?"
		}
		store.payloads[ref+"/patch_json.json"] = fmt.Sprintf(`{"changed_folders":[],"changed_files":{"":[{"sign":"%s","new_name":"file.txt","hash":"%s"}]}}`, sign, ref)
	}
	store.payloads["base/changes/base.txt"] = "kept\r\nfirst\r\n"
	store.payloads["second/changes/second.txt"] = "@@ -2,1 +2,1 @@\n-first\n+second\n"
	store.payloads["third/changes/third.txt"] = "@@ -2,1 +2,1 @@\n-second\n+third\n"
	lines, err := NewHistory(store).Blame(t.Context(), "file.txt", refs)
	if err != nil || len(lines) != 2 || lines[0].CID != "base" || lines[1].CID != "third" || lines[1].Text != "third" {
		t.Fatalf("blame = %+v, %v", lines, err)
	}
	for _, ref := range refs {
		if reads := store.reads[ref+"/changes/"+ref+".txt"]; reads != 1 {
			t.Fatalf("read %s payload %d times", ref, reads)
		}
	}
}

func TestHistoryExtractsSameLengthEditsAfterBase(t *testing.T) {
	store := &countedPatchStore{reads: map[string]int{}, payloads: map[string]string{
		"base/patch_json.json":      `{"changed_folders":[],"changed_files":{"":[{"sign":"+","new_name":"file.txt","hash":"base"}]}}`,
		"first/patch_json.json":     `{"changed_folders":[],"changed_files":{"":[{"sign":"?","new_name":"file.txt","hash":"first"}]}}`,
		"second/patch_json.json":    `{"changed_folders":[],"changed_files":{"":[{"sign":"?","new_name":"file.txt","hash":"second"}]}}`,
		"base/changes/base.txt":     "alpha\nrevision-00\nomega\n",
		"first/changes/first.txt":   "@@ -1,3 +1,3 @@\n alpha\n-revision-00\n+revision-01\n omega\n",
		"second/changes/second.txt": "@@ -1,3 +1,3 @@\n alpha\n-revision-01\n+revision-02\n omega\n",
	}}

	history := NewHistory(store)
	baseTree, err := history.Load(t.Context(), []string{"base"})
	if err != nil {
		t.Fatal(err)
	}
	targetTree, err := history.Replay(t.Context(), baseTree, []string{"first", "second"})
	if err != nil {
		t.Fatal(err)
	}
	scratch := []byte("alpha\nrevision-00\nomega\n")
	edits, applicable, err := history.PlanTextEdits(t.Context(), "file.txt", baseTree.Files["file.txt"], targetTree.Files["file.txt"], scratch)
	if err != nil || !applicable {
		t.Fatalf("extract edits: applicable=%v err=%v", applicable, err)
	}
	if len(edits) != 1 || edits[0].Offset != 16 || string(edits[0].Before) != "0" || string(edits[0].After) != "2" || string(scratch) != "alpha\nrevision-02\nomega\n" {
		t.Fatalf("edits = %#v", edits)
	}
}
