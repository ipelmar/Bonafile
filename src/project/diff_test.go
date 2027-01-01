package project

import (
	"strings"
	"testing"
)

func TestDiffEndings(t *testing.T) {
	for _, tc := range []struct{ old, next, want string }{
		{"", "\n", "+\n"}, {"\n", "", "-\n"}, {"x", "x\n", "-x\n\\ No newline at end of file\n+x\n"}, {"x\n", "x", "-x\n+x\n\\ No newline at end of file\n"}, {"a\nb\n", "a\nc\n", " a\n-b\n+c\n"},
	} {
		var out strings.Builder
		err := FormatDiff(&out, FileDiff{Path: "x.txt", Before: []byte(tc.old), After: []byte(tc.next), BeforeExists: true, AfterExists: true})
		if err != nil || !strings.HasSuffix(out.String(), tc.want) {
			t.Fatalf("want suffix %q got %q: %v", tc.want, out.String(), err)
		}
	}
}

func TestLargeDiffKeepsContextAndOriginalLineNumbers(t *testing.T) {
	prefix := strings.Repeat("unchanged before\n", 4000)
	suffix := strings.Repeat("unchanged after\n", 4000)
	var output strings.Builder
	err := FormatDiff(&output, FileDiff{
		Path: "large.txt", Before: []byte(prefix + "old\n" + suffix), After: []byte(prefix + "new\n" + suffix),
		BeforeExists: true, AfterExists: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "@@ -3998,7 +3998,7 @@") ||
		strings.Count(output.String(), "unchanged before") != 3 ||
		strings.Count(output.String(), "unchanged after") != 3 ||
		!strings.Contains(output.String(), "-old\n+new\n") {
		t.Fatalf("unexpected large-file diff (%d bytes): %.350s", output.Len(), output.String())
	}
}
