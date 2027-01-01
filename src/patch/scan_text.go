package patch

import (
	"bytes"
	"context"
	"errors"
	"io"
)

func hashWorktreeText(ctx context.Context, destination io.Writer, source io.Reader, buffer []byte) error {
	limited := &io.LimitedReader{R: source, N: maxTextFileBytes + 1}
	previousCR := false
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		size, readErr := limited.Read(buffer)
		if limited.N == 0 {
			return errors.New("text file exceeds 32 MiB")
		}
		if size > 0 {
			chunk := buffer[:size]
			start := 0
			if previousCR && chunk[0] == '\n' {
				start = 1
			}
			previousCR = chunk[len(chunk)-1] == '\r'
			chunk = chunk[start:]
			if first := bytes.IndexByte(chunk, '\r'); first >= 0 {
				chunk = normalizeScanChunk(chunk, first)
			}
			if _, err := destination.Write(chunk); err != nil {
				return err
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

func normalizeScanChunk(chunk []byte, firstCR int) []byte {
	written := firstCR
	for index := firstCR; index < len(chunk); index++ {
		character := chunk[index]
		if character == '\r' {
			character = '\n'
			if index+1 < len(chunk) && chunk[index+1] == '\n' {
				index++
			}
		}
		chunk[written] = character
		written++
	}
	return chunk[:written]
}
