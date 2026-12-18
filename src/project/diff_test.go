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
