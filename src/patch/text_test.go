package patch

import (
	"reflect"
	"testing"
)

func TestTextDeltaRoundTrip(t *testing.T) {
	tests := []struct {
		name   string
		before string
		after  string
	}{
		{name: "replace line with context", before: "first\nold\nlast\n", after: "first\nnew\nlast\n"},
		{name: "insert into empty file", after: "new line\n"},
		{name: "delete all content", before: "old line\n"},
		{name: "unterminated final line", before: "before", after: "after"},
		{name: "append line", before: "first\n", after: "first\nsecond\n"},
		{name: "preserve unchanged file", before: "same\n", after: "same\n"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			delta := makeDelta(test.before, test.after)
			if test.before == test.after {
				if delta != "" {
					t.Fatalf("unchanged content produced delta %q", delta)
				}
				return
			}
			got, err := applyDelta(test.before, delta)
			if err != nil {
				t.Fatalf("applyDelta() error = %v", err)
			}
			if got != test.after {
				t.Fatalf("applyDelta() = %q, want %q", got, test.after)
			}
		})
	}
}

func TestApplyDeltaRejectsInvalidAndMismatchedPatch(t *testing.T) {
	tests := []struct {
		name, before, delta string
	}{
		{name: "empty edit with missing-newline marker", before: "old\n", delta: "@@ -1 +1 @@\n\n\\\n"},
		{name: "invalid header", before: "old\n", delta: "not a hunk\n"},
		{name: "wrong source line", before: "old\n", delta: "@@ -1 +1 @@\n-other\n+new\n"},
		{name: "out of range", before: "old\n", delta: "@@ -3 +3 @@\n-old\n+new\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := applyDelta(test.before, test.delta); err == nil {
				t.Fatal("applyDelta() unexpectedly accepted an invalid patch")
			}
		})
	}
}

func TestTextClassificationKeepsStorageAndPreviewRulesSeparate(t *testing.T) {
	for _, name := range []string{"README.md", "src/main.ts", ".env.local"} {
		if !IsLineText(name) {
			t.Errorf("IsLineText(%q) = false, want true", name)
		}
	}
	if IsText("README.md") {
		t.Fatal("Markdown storage classification changed; legacy manifests must remain compatible")
	}
	if IsLineText("image.png") {
		t.Fatal("binary image was classified as line text")
	}
}

func TestChangedReturnsSortedPaths(t *testing.T) {
	before := Tree{
		Folders: map[string]struct{}{"removed": {}, "kept": {}},
		Files: map[string]File{
			"changed.txt": {Hash: "old"},
			"removed.txt": {Hash: "same"},
		},
	}
	after := Tree{
		Folders: map[string]struct{}{"added": {}, "kept": {}},
		Files: map[string]File{
			"changed.txt": {Hash: "new"},
			"added.txt":   {Hash: "same"},
		},
	}
	want := []string{"added", "added.txt", "changed.txt", "removed", "removed.txt"}
	if got := Changed(before, after); !reflect.DeepEqual(got, want) {
		t.Fatalf("Changed() = %v, want %v", got, want)
	}
}

func TestDeltaKeepsLegacyHunkBytes(t *testing.T) {
	for _, test := range []struct{ before, after, want string }{
		{"one\nold\nthree\n", "one\nnew\nthree\n", "@@ -2,1 +2,1 @@\n-old\n+new\n"},
		{"one\n", "one\ntwo", "@@ -1,0 +2,1 @@\n+two\n\\\n"},
		{"one\ntwo", "one\n", "@@ -2,1 +1,0 @@\n-two\n\\\n"},
	} {
		if got := makeDelta(test.before, test.after); got != test.want {
			t.Fatalf("patch bytes changed: got %q, want %q", got, test.want)
		}
	}
}

func TestApplyLegacyMultiHunkDelta(t *testing.T) {
	original := "one\ntwo\nthree\nfour"
	delta := "--- a/file\n+++ b/file\n@@ -1,2 +1,2 @@\n one\n-two\n+SECOND\n@@ -4 +4 @@\n-four\n\\ No newline at end of file\n+FOUR\n"
	got, err := applyDelta(original, delta)
	if err != nil || got != "one\nSECOND\nthree\nFOUR\n" {
		t.Fatalf("legacy patch = %q, %v", got, err)
	}
}

func FuzzTextDeltaRoundTrip(f *testing.F) {
	f.Add("line\r\nold\nlast", "line\r\nnew\nlast")
	f.Add("a\nb\n", "a\n\nb\n")
	f.Add("", "\r")
	f.Fuzz(func(t *testing.T, before, after string) {
		before, after = normalizeText(before), normalizeText(after)
		result, err := applyDelta(before, makeDelta(before, after))
		if err != nil || result != after {
			t.Fatalf("delta round trip: got %q, want %q, error %v", result, after, err)
		}
	})
}
