package project

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func newUpdateFixture(t *testing.T, before, after, delta string) (*Service, details, string) {
	t.Helper()
	key := contentHash(delta)
	store := &largePatchStore{objects: map[string]string{
		"base/patch_json.json":           largePatchManifest(1, "+", contentHash(before), "", true),
		"update/patch_json.json":         largePatchManifest(1, "?", key, contentHash(after), false),
		"update/changes/" + key + ".txt": delta,
	}}
	service, err := New(t.TempDir(), store)
	if err != nil {
		t.Fatal(err)
	}
	d := details{Name: "test", Path: t.TempDir(), Changes: []string{"base"}}
	path := filepath.Join(d.Path, "src", largePatchFilename(0))
	if err := os.Mkdir(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(before), 0600); err != nil {
		t.Fatal(err)
	}
	return service, d, path
}

func TestUpdateFromVerifiedLocalBase(t *testing.T) {
	for _, test := range []struct{ name, before, after, delta string }{
		{"two hunks", "foo\nkeep\nbar", "FOO\nkeep\nBAR", "@@ -1 +1 @@\n-foo\n+FOO\n@@ -3 +3 @@\n-bar\n\\\n+BAR\n\\\n"},
		{"insert", "foo\nbar\n", "foo\nmore\nbar\n", "@@ -1,0 +2,1 @@\n+more\n"},
		{"delete", "foo\nbar\n", "bar\n", "@@ -1,1 +0,0 @@\n-foo\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, d, path := newUpdateFixture(t, test.before, test.after, test.delta)
			state := t.TempDir()
			if err := writeDetails(state, d); err != nil {
				t.Fatal(err)
			}
			changes := []string{"base", "update"}
			if err := s.update(t.Context(), state, d, changes, Resolution{}); err != nil {
				t.Fatal(err)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != test.after {
				t.Fatalf("file = %q, %v", data, err)
			}
			if saved, err := readDetails(state); err != nil || !slices.Equal(saved.Changes, changes) {
				t.Fatalf("changes=%v, %v", saved.Changes, err)
			}
		})
	}
}

func TestDirectUpdateRollsBackAfterFilesClosed(t *testing.T) {
	const before = "foo\nkeep\nbar\n"
	s, d, path := newUpdateFixture(t, before, "FOO\nkeep\nBAR\n", "@@ -1 +1 @@\n-foo\n+FOO\n@@ -3 +3 @@\n-bar\n+BAR\n")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !singleLink(info) {
		t.Skip("direct writes require link count support")
	}
	err = s.update(t.Context(), filepath.Join(t.TempDir(), "missing"), d, []string{"base", "update"}, Resolution{})
	if err == nil || !strings.Contains(err.Error(), "save updated project state") {
		t.Fatalf("expected state failure, got %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != before {
		t.Fatalf("rollback = %q, %v", data, err)
	}
}

func TestUpdateProtectsOtherLinksAndLocalEdits(t *testing.T) {
	const delta = "@@ -1 +1 @@\n-foo\n+bar\n"
	t.Run("hard link", func(t *testing.T) {
		s, d, path := newUpdateFixture(t, "foo\n", "bar\n", delta)
		other := filepath.Join(t.TempDir(), "alias")
		if err := os.Link(path, other); err != nil {
			t.Skip(err)
		}
		state := t.TempDir()
		if err := writeDetails(state, d); err != nil {
			t.Fatal(err)
		}
		if err := s.update(t.Context(), state, d, []string{"base", "update"}, Resolution{}); err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(other); err != nil || string(data) != "foo\n" {
			t.Fatalf("alias = %q, %v", data, err)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != "bar\n" {
			t.Fatalf("checkout = %q, %v", data, err)
		}
	})
	t.Run("unrelated local edit in touched file", func(t *testing.T) {
		s, d, path := newUpdateFixture(t, "foo\nold\n", "bar\nold\n", delta)
		if err := os.WriteFile(path, []byte("foo\nnew\n"), 0600); err != nil {
			t.Fatal(err)
		}
		err := s.update(t.Context(), t.TempDir(), d, []string{"base", "update"}, Resolution{})
		if err == nil || !strings.Contains(err.Error(), "choose a resolution") {
			t.Fatalf("expected conflict, got %v", err)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != "foo\nnew\n" {
			t.Fatalf("local edit = %q, %v", data, err)
		}
	})
	t.Run("wrong target hash", func(t *testing.T) {
		s, d, path := newUpdateFixture(t, "foo\n", "baz\n", delta)
		err := s.update(t.Context(), t.TempDir(), d, []string{"base", "update"}, Resolution{})
		if err == nil || !strings.Contains(err.Error(), "incorrect target hash") {
			t.Fatalf("expected hash error, got %v", err)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != "foo\n" {
			t.Fatalf("file = %q, %v", data, err)
		}
	})
}
