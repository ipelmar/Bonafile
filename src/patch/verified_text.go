package patch

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
)

// Stage text as it is read, while hashing the normalized bytes used by the
// manifest. New files keep their original bytes in the persisted payload.
func readVerifiedText(name, expected string, out io.Writer, read func(string, io.Writer) error, normalizeOutput bool) error {
	hash := sha256.New()
	normalizer := &textNormalizationWriter{destination: hash}
	var writer io.Writer
	if normalizeOutput {
		normalizer.destination = io.MultiWriter(out, hash)
		writer = normalizer
	} else {
		writer = io.MultiWriter(out, normalizer)
	}
	if err := read(name, &limitedBuffer{destination: writer, remaining: maxTextFileBytes}); err != nil {
		return err
	}
	var digest [sha256.Size]byte
	if hex.EncodeToString(hash.Sum(digest[:0])) != expected {
		return fmt.Errorf("%q changed while reading its snapshot; retry", name)
	}
	return nil
}

type textNormalizationWriter struct {
	destination io.Writer
	buffer      []byte
	previousCR  bool
}

func (writer *textNormalizationWriter) Write(data []byte) (int, error) {
	total := len(data)
	for len(data) > 0 {
		size := min(len(data), 32<<10)
		chunk := data[:size]
		data = data[size:]
		start := 0
		if writer.previousCR && chunk[0] == '\n' {
			start = 1
		}
		writer.previousCR = chunk[len(chunk)-1] == '\r'
		chunk = chunk[start:]
		if first := bytes.IndexByte(chunk, '\r'); first >= 0 {
			writer.buffer = append(writer.buffer[:0], chunk...)
			chunk = normalizeScanChunk(writer.buffer, first)
		}
		written, err := writer.destination.Write(chunk)
		if err != nil {
			return total - len(data) - size, err
		}
		if written != len(chunk) {
			return total - len(data) - size, io.ErrShortWrite
		}
	}
	return total, nil
}
