package patch

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestStreamingReadEnforcesSizeLimit(t *testing.T) {
	var destination bytes.Buffer
	writer := &limitedBuffer{destination: &destination, remaining: 4}
	// Hide WriterTo so io.Copy exercises its destination-side fast path.
	reader := struct{ io.Reader }{strings.NewReader("12345")}
	if _, err := io.Copy(writer, reader); err == nil || destination.Len() > 4 {
		t.Fatalf("copied %d bytes with error %v", destination.Len(), err)
	}
}
