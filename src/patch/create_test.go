package patch

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConcurrentPatchRoundTrip(t *testing.T) {
	before, after := Empty(), Empty()
	store := &countedPatchStore{reads: map[string]int{}, payloads: map[string]string{}}
	contents := map[string]string{}
	gap := strings.Repeat("unchanged\n", 200)
	initial := "start\n" + gap + "end\n"
	store.payloads["base/changes/base.txt"] = initial
	for index := range 48 {
		name := fmt.Sprintf("src/file-%03d.txt", index)
		data := fmt.Sprintf("start-%d\n%send-%d\n", index%3, gap, index%3)
		switch index % 6 {
		case 4:
			data = "added\n"
		case 5:
			data = "added\r\n"
		default:
			before.Files[name] = File{Hash: fmt.Sprintf("%x", sha256.Sum256([]byte(initial))), latest: &payload{cid: "base", name: "base.txt", count: 1}}
		}
		contents[name] = data
		after.Files[name] = File{Hash: fmt.Sprintf("%x", sha256.Sum256([]byte(normalizeText(data))))}
	}
	h := NewHistory(store)
	read := func(name string, out io.Writer) error { _, err := io.WriteString(out, contents[name]); return err }
	var first []byte
	for pass := range 2 {
		stage := t.TempDir()
		create := h.CreateFromConcurrent
		if pass == 1 {
			create = h.CreateFrom
		}
		if err := create(t.Context(), stage, before, after, read); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(stage, "patch_json.json"))
		if err != nil {
			t.Fatal(err)
		}
		if pass == 0 {
			first = data
		} else if !bytes.Equal(first, data) {
			t.Fatal("concurrent writer produced different manifest")
		}
		store.payloads["next/patch_json.json"] = string(data)
		files, err := os.ReadDir(filepath.Join(stage, "changes"))
		if err != nil || len(files) != 4 {
			t.Fatalf("expected 4 unique payloads, got %d, %v", len(files), err)
		}
		for _, file := range files {
			data, err := os.ReadFile(filepath.Join(stage, "changes", file.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if len(data) > 120 {
				t.Fatalf("unchanged gap retained (%d bytes)", len(data))
			}
			key := "next/changes/" + file.Name()
			if pass == 1 && string(data) != store.payloads[key] {
				t.Fatal("payload bytes depend on worker order")
			}
			store.payloads[key] = string(data)
		}
	}
	if got := store.reads["base/changes/base.txt"]; got != 1 {
		t.Fatalf("read shared base %d times", got)
	}
	target, err := h.Replay(t.Context(), before, []string{"next"})
	if err != nil {
		t.Fatal(err)
	}
	for name, file := range target.Files {
		got, err := h.Text(t.Context(), file)
		if err != nil || normalizeText(got) != normalizeText(contents[name]) {
			t.Fatalf("bad replay of %s: %v", name, err)
		}
	}
}
