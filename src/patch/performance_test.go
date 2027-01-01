package patch

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkSparsePatchCreation(b *testing.B) {
	before, after := Empty(), Empty()
	for index := range 25000 {
		name := fmt.Sprintf("file%06d.bin", index)
		before.Files[name] = File{Hash: "existing"}
		after.Files[name] = before.Files[name]
	}
	after.Files["new.txt"] = File{Hash: "11507a0e2f5e69d5dfa40a62a1bd7b6ee57e6bcd85c67c9b8431b36fff21c437"}
	directory := b.TempDir()
	stage := filepath.Join(directory, "patch")
	history := NewHistory(nil)
	read := func(_ string, out io.Writer) error {
		_, err := io.WriteString(out, "new")
		return err
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := os.Mkdir(stage, 0700); err != nil {
			b.Fatal(err)
		}
		if err := history.CreateFrom(b.Context(), stage, before, after, read); err != nil {
			b.Fatal(err)
		}
		if err := os.RemoveAll(stage); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLargeTextPatch(b *testing.B) {
	prefix := strings.Repeat("existing line in source file\n", 150000)
	suffix := strings.Repeat("later line in source file\n", 150000)
	before, after := prefix+"before\n"+suffix, prefix+"after\n"+suffix

	b.Run("create", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			if delta := makeDelta(before, after); delta == "" {
				b.Fatal("empty delta")
			}
		}
	})
	b.Run("apply", func(b *testing.B) {
		delta := makeDelta(before, after)
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if result, err := applyDelta(before, delta); err != nil || len(result) != len(after) {
				b.Fatalf("invalid reconstructed file: %v", err)
			}
		}
	})
}

func BenchmarkDistantEdits(b *testing.B) {
	gap := strings.Repeat("existing line in source file\n", 150000)
	before, after := "old\n"+gap+"end\n", "new\n"+gap+"fin\n"
	delta := makeDelta(before, after)
	if result, err := applyDelta(before, delta); err != nil || result != after {
		b.Fatalf("round trip failed: %v", err)
	}
	b.Run("create", func(b *testing.B) {
		b.ReportAllocs()
		b.ReportMetric(float64(len(delta)), "bytes/patch")
		for range b.N {
			if got := makeDelta(before, after); len(got) != len(delta) {
				b.Fatal("inconsistent patch")
			}
		}
	})
	b.Run("apply", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			if result, err := applyDelta(before, delta); err != nil || len(result) != len(after) {
				b.Fatalf("apply: %v", err)
			}
		}
	})
}

func BenchmarkCreate200ModifiedFiles(b *testing.B) {
	before, after := Empty(), Empty()
	store := &countedPatchStore{reads: map[string]int{}, payloads: map[string]string{}}
	files := make(map[string]string)
	gap := strings.Repeat("unchanged source line\n", 4096)
	for index := range 200 {
		name := fmt.Sprintf("src/file-%03d.go", index)
		base := fmt.Sprintf("version %d\n%send %d\n", index, gap, index)
		next := fmt.Sprintf("revision %d\n%sdone %d\n", index, gap, index)
		files[name] = next
		store.payloads["base/changes/"+name] = base
		before.Files[name] = File{Hash: fmt.Sprintf("%x", sha256.Sum256([]byte(base))), latest: &payload{cid: "base", name: name, count: 1}}
		after.Files[name] = File{Hash: fmt.Sprintf("%x", sha256.Sum256([]byte(next)))}
	}
	read := func(name string, out io.Writer) error { _, err := io.WriteString(out, files[name]); return err }
	for _, workers := range []int{1, 4} {
		b.Run(fmt.Sprintf("%d-workers", workers), func(b *testing.B) {
			b.ReportAllocs()
			dir := b.TempDir()
			b.ResetTimer()
			for range b.N {
				h := NewHistory(store)
				if err := h.createFrom(b.Context(), dir, before, after, read, workers); err != nil {
					b.Fatal(err)
				}
				b.StopTimer()
				if err := os.RemoveAll(filepath.Join(dir, "changes")); err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
			}
		})
	}
}
