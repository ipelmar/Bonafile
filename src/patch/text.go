package patch

import (
	"fmt"
	"path"
	"regexp"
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
	old, next := splitLines(before), splitLines(after)
	first := 0
	for first < len(old) && first < len(next) && old[first] == next[first] {
		first++
	}
	endOld, endNew := len(old), len(next)
	for endOld > first && endNew > first && old[endOld-1] == next[endNew-1] {
		endOld--
		endNew--
	}
	if first == endOld && first == endNew {
		return ""
	}
	rangeAt := func(end int) string {
		count := end - first
		if count == 0 {
			return fmt.Sprintf("%d,0", first)
		}
		return fmt.Sprintf("%d,%d", first+1, count)
	}
	var delta strings.Builder
	fmt.Fprintf(&delta, "@@ -%s +%s @@\n", rangeAt(endOld), rangeAt(endNew))
	write := func(sign byte, values []string) {
		for _, line := range values {
			delta.WriteByte(sign)
			delta.WriteString(line)
			if !strings.HasSuffix(line, "\n") {
				delta.WriteString("\n\\\n")
			}
		}
	}
	write('-', old[first:endOld])
	write('+', next[first:endNew])
	return delta.String()
}

var hunk = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

func applyDelta(before, delta string) (string, error) {
	old, edits := splitLines(before), splitLines(delta)
	var result strings.Builder
	cursor, i := 0, 0
	for i < len(edits) && (strings.HasPrefix(edits[i], "--- ") || strings.HasPrefix(edits[i], "+++ ")) {
		i++
	}
	for i < len(edits) {
		header := hunk.FindStringSubmatch(edits[i])
		if header == nil {
			return "", fmt.Errorf("invalid patch hunk at line %d", i+1)
		}
		number := func(raw string, defaultValue int) int {
			if raw == "" {
				return defaultValue
			}
			n, err := strconv.Atoi(raw)
			if err != nil {
				return -1
			}
			return n
		}
		start, removed, added := number(header[1], 0), number(header[2], 1), number(header[4], 1)
		if removed != 0 {
			start--
		}
		if start < cursor || start > len(old) || removed < 0 || removed > len(old)-start || added < 0 {
			return "", fmt.Errorf("invalid patch range at line %d", i+1)
		}
		for _, line := range old[cursor:start] {
			result.WriteString(line)
		}
		cursor = start
		i++
		for i < len(edits) && !strings.HasPrefix(edits[i], "@@") {
			edit := edits[i]
			i++
			if i < len(edits) && strings.HasPrefix(edits[i], "\\") {
				edit = strings.TrimSuffix(edit, "\n")
				i++
			}
			switch edit[0] {
			case '-', ' ':
				if removed == 0 || cursor >= len(old) || old[cursor] != edit[1:] {
					return "", fmt.Errorf("patch does not match original at line %d", cursor+1)
				}
				cursor++
				removed--
			case '+':
			default:
				return "", fmt.Errorf("invalid patch edit at line %d", i)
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
	for _, line := range old[cursor:] {
		result.WriteString(line)
	}
	return result.String(), nil
}
