package patch

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func ignoreFixture(t *testing.T, files map[string]string) (*os.Root, string) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		name = filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root, dir
}

func TestScanIgnoreRules(t *testing.T) {
	root, dir := ignoreFixture(t, map[string]string{
		".gitignore":     "# comment\n*.log\n!keep.log\n/root-only\nbuild/\n**/cache/**\n\\#secret\n\\!secret\nspace\\ \nblocked/\n!blocked/keep.txt\n",
		"src/.gitignore": "!nested.log\nlocal.txt\n",
		"app.log":        "ignored", "drop.log": "drop", "keep.log": "keep",
		"root-only": "drop", "src/root-only": "keep",
		"build/link": "drop", "src/cache/drop.txt": "drop", "src/file.txt": "keep",
		"#secret": "drop", "!secret": "drop", "space ": "drop",
		"src/local.txt": "drop", "local.txt": "keep", "src/nested.log": "included",
		"blocked/keep.txt": "drop",
		".git/config":      "metadata", ".patches/HEAD.json": "metadata",
	})
	// Ignored unsupported entries must not make scans fail.
	if err := os.Symlink("missing", filepath.Join(dir, "build", "symlink")); err != nil {
		t.Fatal(err)
	}
	tree, err := Scan(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".gitignore", "keep.log", "local.txt", "src/.gitignore", "src/file.txt", "src/nested.log", "src/root-only"}
	if !slices.Equal(tree.Paths(), want) {
		t.Fatalf("got %v, want %v", tree.Paths(), want)
	}
}

func TestIgnoreKeepsTrackedFilesInsideExcludedFolders(t *testing.T) {
	root, dir := ignoreFixture(t, map[string]string{"tracked/a.txt": "old", "keep.log": "old"})
	before, err := Scan(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{".gitignore": "tracked/\n*.log\n", "tracked/a.txt": "new", "tracked/new.txt": "ignored", "tracked/.gitignore": "!new.txt\n", "new.log": "ignored"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	after, err := Scan(t.Context(), root, before)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := after.Files["keep.log"]; !ok {
		t.Fatal("tracked file disappeared")
	}
	if after.Files["tracked/a.txt"].Hash == before.Files["tracked/a.txt"].Hash {
		t.Fatal("tracked edit hidden")
	}
	if _, ok := after.Files["tracked/new.txt"]; ok {
		t.Fatal("ignored sibling included")
	}
	if err := os.Remove(filepath.Join(dir, "keep.log")); err != nil {
		t.Fatal(err)
	}
	after, err = Scan(t.Context(), root, before)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := after.Files["keep.log"]; ok {
		t.Fatal("tracked deletion hidden")
	}
}

func TestScanIgnoreCancellationAndOversizedRules(t *testing.T) {
	root, dir := ignoreFixture(t, map[string]string{"file": "x"})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Scan(ctx, root); err == nil {
		t.Fatal("canceled scan succeeded")
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), make([]byte, maxIgnoreFileBytes+1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Scan(t.Context(), root); err == nil {
		t.Fatal("oversized ignore file accepted")
	}
}

func TestSelectiveScanPreservesIgnoreAndTrackedRules(t *testing.T) {
	root, _ := ignoreFixture(t, map[string]string{
		".gitignore":     "*.log\nblocked/\n",
		"src/.gitignore": "!keep.log\n",
		"src/keep.log":   "kept", "src/drop.log": "ignored", "blocked/tracked.log": "tracked",
	})
	tree, exact, err := ScanRegularFiles(t.Context(), root, []string{"src/keep.log"})
	if err != nil || !exact || len(tree.Files) != 1 {
		t.Fatalf("nested exception: %v %v %v", tree, exact, err)
	}
	if _, exact, err := ScanRegularFiles(t.Context(), root, []string{"src/drop.log"}); err != nil || exact {
		t.Fatalf("ignored untracked file: %v %v", exact, err)
	}
	tracked := Empty()
	tracked.Files["blocked/tracked.log"] = File{Hash: "old"}
	tree, exact, err = ScanRegularFiles(t.Context(), root, []string{"blocked/tracked.log"}, tracked)
	if err != nil || !exact || len(tree.Files) != 1 {
		t.Fatalf("tracked exception: %v %v %v", tree, exact, err)
	}
}
