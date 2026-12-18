package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCheckoutPaths(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{".patches", "src"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".patches", "HEAD.json"), []byte(`{"branch":"demo"}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(root, "src"))
	for _, tc := range []struct{ input, want string }{
		{"file.txt", "src/file.txt"}, {"./file.txt", "src/file.txt"}, {"../file.txt", "file.txt"}, {".", "src"}, {filepath.Join(root, "a"), "a"}, {"../../other", ""}, {"", ""},
	} {
		t.Run(tc.input, func(t *testing.T) {
			paths, err := checkoutPaths([]string{tc.input})
			if tc.want == "" {
				if err == nil {
					t.Fatal("accepted invalid path")
				}
				return
			}
			if err != nil || !slices.Equal(paths, []string{tc.want}) {
				t.Fatalf("%v %v", paths, err)
			}
		})
	}
}

func TestRestoreRequiresUnambiguousChoice(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"file"}, "--discard"}, {[]string{"--staged", "--discard", "file"}, "either"}, {[]string{"--discard", "--all", "file"}, "either"}, {[]string{"--discard"}, "usage"},
	} {
		err := runRestore(t.Context(), nil, tc.args, io.Discard, io.Discard)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%v: %v", tc.args, err)
		}
	}
}
