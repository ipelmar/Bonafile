package patch

import (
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
