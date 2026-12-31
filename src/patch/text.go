package patch

import (
	"fmt"
	"path"
	"strconv"
	"strings"
)

func IsText(name string) bool {
	base := path.Base(name)
	ext := path.Ext(base)
	if strings.Trim(base[:len(base)-len(ext)], ".") == "" {
		return false
	}
	switch ext {
	case ".txt", ".c", ".cpp", ".cc", ".java", ".py", ".js", ".html", ".css", ".php", ".rb",
		".swift", ".go", ".pl", ".lua", ".sh", ".xml", ".json", ".yaml", ".yml", ".cfg", ".asm", ".h":
		return true
	}
	return false
}

// IsLineText identifies source and documentation paths that can be presented
// as line diffs. It does not affect the persisted patch encoding selected by
// IsText, preserving compatibility with existing patch manifests.
func IsLineText(name string) bool {
	if IsText(name) {
		return true
	}
	base := strings.ToLower(path.Base(name))
	if strings.HasPrefix(base, ".env") {
		return true
	}
	switch path.Ext(base) {
	case ".md", ".mdx", ".rst", ".adoc", ".txt", ".ts", ".tsx", ".jsx", ".mjs", ".cjs",
		".rs", ".toml", ".sql", ".json5", ".jsonc", ".vue", ".svelte", ".graphql", ".proto",
		".kt", ".kts", ".cs", ".scala", ".dart", ".ex", ".exs", ".r", ".properties", ".ini":
		return true
	default:
		return false
	}
}

func normalizeText(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	result := strings.SplitAfter(text, "\n")
	if result[len(result)-1] == "" {
		result = result[:len(result)-1]
	}
	return result
}

// A single hunk also works with the original Python reader, which uses the
// new line offset to locate a hunk in the old file.
func makeDelta(before, after string) string {
	first := 0
	for before != "" && after != "" {
		old, restOld := takeLine(before)
		next, restNew := takeLine(after)
		if old != next {
			break
		}
		before, after = restOld, restNew
		first++
	}
	for before != "" && after != "" {
		oldStart, newStart := lastLineStart(before), lastLineStart(after)
		if before[oldStart:] != after[newStart:] {
			break
		}
		before, after = before[:oldStart], after[:newStart]
	}
	if before == "" && after == "" {
		return ""
	}
	rangeAt := func(text string) string {
		if text == "" {
			return fmt.Sprintf("%d,0", first)
		}
		count := strings.Count(text, "\n")
		if !strings.HasSuffix(text, "\n") {
			count++
		}
		return fmt.Sprintf("%d,%d", first+1, count)
	}
	var delta strings.Builder
	fmt.Fprintf(&delta, "@@ -%s +%s @@\n", rangeAt(before), rangeAt(after))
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
	return delta.String()
}

func takeLine(text string) (line, rest string) {
	if index := strings.IndexByte(text, '\n'); index >= 0 {
		return text[:index+1], text[index+1:]
	}
	return text, ""
}

func lastLineStart(text string) int {
	end := len(text)
	if text[end-1] == '\n' {
		end--
	}
	return strings.LastIndexByte(text[:end], '\n') + 1
}

func applyDelta(before, delta string) (string, error) {
	patchLine := 1
	for strings.HasPrefix(delta, "--- ") || strings.HasPrefix(delta, "+++ ") {
		_, delta = takeLine(delta)
		patchLine++
	}
	if delta == "" {
		return before, nil
	}
	var result strings.Builder
	result.Grow(len(before))
	originalLine := 0
	for delta != "" {
		headerLine, remaining := takeLine(delta)
		oldStart, removed, newStart, added, ok := parseHunkHeader(headerLine)
		if !ok {
			return "", fmt.Errorf("invalid patch hunk at line %d", patchLine)
		}
		start := oldStart
		if removed != 0 {
			start--
		}
		if start < originalLine || oldStart < 0 || newStart < 0 || removed < 0 || added < 0 {
			return "", fmt.Errorf("invalid patch range at line %d", patchLine)
		}
		prefixLength, complete := skipLines(before, start-originalLine)
		if !complete {
			return "", fmt.Errorf("invalid patch range at line %d", patchLine)
		}
		result.WriteString(before[:prefixLength])
		before = before[prefixLength:]
		originalLine = start
		delta = remaining
		patchLine++
		for delta != "" && !strings.HasPrefix(delta, "@@") {
			var edit string
			edit, delta = takeLine(delta)
			editLine := patchLine
			patchLine++
			if strings.HasPrefix(delta, "\\") {
				edit = strings.TrimSuffix(edit, "\n")
				_, delta = takeLine(delta)
				patchLine++
			}
			if edit == "" {
				return "", fmt.Errorf("invalid patch edit at line %d", editLine)
			}
			switch edit[0] {
			case '-', ' ':
				original, rest := takeLine(before)
				if removed == 0 || before == "" || original != edit[1:] {
					return "", fmt.Errorf("patch does not match original at line %d", originalLine+1)
				}
				before = rest
				originalLine++
				removed--
			case '+':
			default:
				return "", fmt.Errorf("invalid patch edit at line %d", editLine)
			}
			if edit[0] != '-' {
				result.WriteString(edit[1:])
				added--
			}
		}
		if removed != 0 || added != 0 {
			return "", fmt.Errorf("patch hunk has incorrect line counts")
		}
	}
	result.WriteString(before)
	return result.String(), nil
}

func parseHunkHeader(header string) (oldStart, removed, newStart, added int, ok bool) {
	if !strings.HasPrefix(header, "@@ -") {
		return 0, 0, 0, 0, false
	}
	index := 4
	var valid bool
	oldStart, index, valid = parseHunkNumber(header, index)
	if !valid {
		return 0, 0, 0, 0, false
	}
	removed = 1
	if index < len(header) && header[index] == ',' {
		removed, index, valid = parseHunkNumber(header, index+1)
		if !valid {
			return 0, 0, 0, 0, false
		}
	}
	if index >= len(header) || header[index] != ' ' || !strings.HasPrefix(header[index:], " +") {
		return 0, 0, 0, 0, false
	}
	newStart, index, valid = parseHunkNumber(header, index+2)
	if !valid {
		return 0, 0, 0, 0, false
	}
	added = 1
	if index < len(header) && header[index] == ',' {
		added, index, valid = parseHunkNumber(header, index+1)
		if !valid {
			return 0, 0, 0, 0, false
		}
	}
	return oldStart, removed, newStart, added, strings.HasPrefix(header[index:], " @@")
}

func parseHunkNumber(header string, index int) (int, int, bool) {
	start := index
	for index < len(header) && header[index] >= '0' && header[index] <= '9' {
		index++
	}
	if start == index {
		return 0, index, false
	}
	number, err := strconv.Atoi(header[start:index])
	return number, index, err == nil
}

func skipLines(text string, lines int) (int, bool) {
	if lines <= 0 {
		return 0, true
	}
	const blockSize = 64 << 10
	offset := 0
	for offset < len(text) {
		end := min(offset+blockSize, len(text))
		newlines := strings.Count(text[offset:end], "\n")
		if lines > newlines {
			lines -= newlines
			offset = end
			continue
		}
		for range lines {
			index := strings.IndexByte(text[offset:], '\n')
			if index < 0 {
				return 0, false
			}
			offset += index + 1
		}
		return offset, true
	}
	if lines == 1 && offset > 0 && text[offset-1] != '\n' {
		return offset, true
	}
	return 0, false
}
