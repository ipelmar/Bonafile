package patch

import (
	"strconv"
	"strings"
)

const compareBlock = 1024

func commonLinePrefix(a, b string) int {
	n := min(len(a), len(b))
	i := 0
	for i+compareBlock <= n && a[i:i+compareBlock] == b[i:i+compareBlock] {
		i += compareBlock
	}
	for i < n && a[i] == b[i] {
		i++
	}
	return strings.LastIndexByte(a[:i], '\n') + 1
}

func trimCommonTail(a, b string) (string, string) {
	i, j := len(a), len(b)
	for i >= compareBlock && j >= compareBlock && a[i-compareBlock:i] == b[j-compareBlock:j] {
		i -= compareBlock
		j -= compareBlock
	}
	if i < len(a) {
		// The block may begin in the middle of either line.
		if end := strings.IndexByte(a[i:], '\n'); end >= 0 {
			a, b = a[:i+end+1], b[:j+end+1]
		}
	}
	for a != "" && b != "" {
		left, right := lastLineStart(a), lastLineStart(b)
		if a[left:] != b[right:] {
			break
		}
		a, b = a[:left], b[:right]
	}
	return a, b
}

// Find nearby matching lines with bounded lookahead, keeping diff work linear
// in file size even for completely different files.
func makeDelta(before, after string) string {
	if before == after {
		return ""
	}
	prefix := commonLinePrefix(before, after)
	oldLine, newLine := strings.Count(before[:prefix], "\n"), strings.Count(before[:prefix], "\n")
	before, after = trimCommonTail(before[prefix:], after[prefix:])
	var delta strings.Builder
	for before != "" && after != "" {
		prefix = commonLinePrefix(before, after)
		if prefix > 0 {
			count := strings.Count(before[:prefix], "\n")
			oldLine += count
			newLine += count
			before = before[prefix:]
			after = after[prefix:]
			continue
		}
		left, right := alignment(before, after)
		if left < 0 {
			break
		}
		writeHunkAt(&delta, oldLine, newLine, before[:left], after[:right])
		oldLine += strings.Count(before[:left], "\n")
		newLine += strings.Count(after[:right], "\n")
		before, after = before[left:], after[right:]
	}
	writeHunkAt(&delta, oldLine, newLine, before, after)
	return delta.String()
}

func alignment(before, after string) (int, int) {
	type position struct{ offset, lines int }
	old := make(map[string]position)
	offset := 0
	for i := 0; i < 64 && offset < len(before); i++ {
		line, _ := takeLine(before[offset:])
		if _, ok := old[line]; !ok {
			old[line] = position{offset, i}
		}
		offset += len(line)
	}
	best, left, right := 129, -1, -1
	offset = 0
	for i := 0; i < 64 && offset < len(after); i++ {
		line, _ := takeLine(after[offset:])
		if match, ok := old[line]; ok && i+match.lines > 0 && i+match.lines < best {
			best, left, right = i+match.lines, match.offset, offset
		}
		offset += len(line)
	}
	return left, right
}

func writeHunkAt(delta *strings.Builder, oldLine, newLine int, before, after string) {
	if before == "" && after == "" {
		return
	}
	var header [64]byte
	writeRange := func(buf []byte, first int, text string) []byte {
		start, count := first, 0
		if text != "" {
			start++
			count = strings.Count(text, "\n")
			if text[len(text)-1] != '\n' {
				count++
			}
		}
		buf = strconv.AppendInt(buf, int64(start), 10)
		return strconv.AppendInt(append(buf, ','), int64(count), 10)
	}
	buf := writeRange(append(header[:0], "@@ -"...), oldLine, before)
	buf = writeRange(append(buf, ' ', '+'), newLine, after)
	delta.Grow(len(buf) + len(before) + len(after) + 16)
	delta.Write(buf)
	delta.WriteString(" @@\n")
	write := func(sign byte, text string) {
		for text != "" {
			line, rest := takeLine(text)
			delta.WriteByte(sign)
			delta.WriteString(line)
			if !strings.HasSuffix(line, "\n") {
				delta.WriteString("\n\\\n")
			}
			text = rest
		}
	}
	write('-', before)
	write('+', after)
}
