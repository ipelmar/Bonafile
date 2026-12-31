package patch

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"testing"
)

type countedPatchStore struct {
	payloads map[string]string
	reads    map[string]int
}

func (store *countedPatchStore) CatPath(_ context.Context, cid, name string, out io.Writer) error {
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
