package patch

import (
	"bytes"
	"crypto/sha256"
	"io"
	"strings"
	"testing"
)

func TestWorktreeTextHashPreservesPatchNewlineNormalization(t *testing.T) {
	for _, size := range []int{1, 2, 5, 32768} {
		for _, text := range []string{"", "\r", "\n", "a\r\nb\rc\n\r\r\n", strings.Repeat("x", 32767) + "\r\nend"} {
			hash := sha256.New()
			if err := hashWorktreeText(t.Context(), hash, strings.NewReader(text), make([]byte, size)); err != nil {
				t.Fatal(err)
			}
			expected := sha256.Sum256([]byte(normalizeText(text)))
			if !bytes.Equal(hash.Sum(nil), expected[:]) {
				t.Fatalf("scan hash disagrees with patch hash with a %d-byte buffer", size)
			}
		}
	}
}

func BenchmarkWorktreeTextHash(b *testing.B) {
	text := strings.Repeat("file contents with CRLF endings\r\n", 250_000)
	b.Run("whole-file", func(b *testing.B) {
		b.SetBytes(int64(len(text)))
		b.ReportAllocs()
		for range b.N {
			hash := sha256.New()
			file, err := io.ReadAll(io.LimitReader(strings.NewReader(text), maxTextFileBytes+1))
			if err != nil {
				b.Fatal(err)
			}
			_, _ = io.WriteString(hash, normalizeText(string(file)))
		}
	})
	b.Run("streaming", func(b *testing.B) {
		b.SetBytes(int64(len(text)))
		b.ReportAllocs()
		buffer := make([]byte, 32<<10)
		for range b.N {
			hash := sha256.New()
			if err := hashWorktreeText(b.Context(), hash, strings.NewReader(text), buffer); err != nil {
				b.Fatal(err)
			}
		}
	})
}
