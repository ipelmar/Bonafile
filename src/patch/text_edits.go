package patch

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
)

const (
	maxPlannedLines      = 1024
	maxPlannedDeltaBytes = 128 << 10
)

type lineEdit struct {
	Line          int
	Before, After string
}

type TextEdit struct {
	Offset        int64
	Before, After []byte
}

// PlanTextEdits applies the new deltas to scratch and returns independent
// byte ranges for both the write and its rollback. Context lines are checked
// even when the final edit cancels an earlier change.
func (h *History) PlanTextEdits(ctx context.Context, name string, base, target File, scratch []byte) ([]TextEdit, bool, error) {
	lines, ok, err := h.lineEditsAfter(ctx, name, base, target)
	if err != nil || !ok {
		return nil, false, err
	}
	offset, number := 0, 1
	var edits []TextEdit
	changedBytes := 0
	for _, line := range lines {
		remaining := line.Line - number
		for remaining > 0 {
			end := min(offset+4096, len(scratch))
			if end == offset {
				return nil, false, nil
			}
			count := bytes.Count(scratch[offset:end], []byte{'\n'})
			if count < remaining {
				offset = end
				remaining -= count
				continue
			}
			for range remaining {
				offset += bytes.IndexByte(scratch[offset:end], '\n') + 1
			}
			break
		}
		end := offset + len(line.Before)
		if end > len(scratch) || string(scratch[offset:end]) != line.Before || (end < len(scratch) && scratch[end-1] != '\n') {
			return nil, false, fmt.Errorf("patch does not match %s at line %d", name, line.Line)
		}
		if line.Before != line.After {
			start, stop := 0, len(line.Before)
			for line.Before[start] == line.After[start] {
				start++
			}
			for line.Before[stop-1] == line.After[stop-1] {
				stop--
			}
			changedBytes += stop - start
			if changedBytes > 64<<10 {
				return nil, false, nil
			}
			edits = append(edits, TextEdit{int64(offset + start), []byte(line.Before[start:stop]), []byte(line.After[start:stop])})
			copy(scratch[offset+start:], line.After[start:stop])
		}
		offset, number = end, line.Line+1
	}
	return edits, true, nil
}

// lineEditsAfter extracts stable, same-length line replacements added after
// base. It can update those byte ranges without rebuilding the whole file.
func (h *History) lineEditsAfter(ctx context.Context, name string, base, target File) ([]lineEdit, bool, error) {
	if !IsText(name) || base.latest == nil {
		return nil, false, nil
	}
	var reverse []*payload
	part := target.latest
	for part != nil && part != base.latest {
		reverse = append(reverse, part)
		part = part.previous
	}
	if part != base.latest {
		return nil, false, nil
	}
	changesByLine := make(map[int]lineEdit)
	for index := len(reverse) - 1; index >= 0; index-- {
		part := reverse[index]
		data, err := h.readPayload(ctx, part)
		if err != nil {
			return nil, false, err
		}
		if len(data) > maxPlannedDeltaBytes {
			return nil, false, nil
		}
		changes, ok := sameLengthLineReplacements(normalizeText(data))
		if !ok {
			return nil, false, nil
		}
		for _, change := range changes {
			previous, exists := changesByLine[change.Line]
			if exists {
				if previous.After != change.Before {
					return nil, false, fmt.Errorf("patch %s does not follow its previous line edit", part.cid)
				}
				previous.After = change.After
				changesByLine[change.Line] = previous
			} else {
				if len(changesByLine) >= maxPlannedLines {
					return nil, false, nil
				}
				changesByLine[change.Line] = change
			}
		}
	}
	lines := make([]int, 0, len(changesByLine))
	for line := range changesByLine {
		lines = append(lines, line)
	}
	slices.Sort(lines)
	result := make([]lineEdit, 0, len(lines))
	for _, line := range lines {
		result = append(result, changesByLine[line])
	}
	return result, true, nil
}

func sameLengthLineReplacements(delta string) ([]lineEdit, bool) {
	for strings.HasPrefix(delta, "--- ") || strings.HasPrefix(delta, "+++ ") {
		_, delta = takeLine(delta)
	}
	var replacements []lineEdit
	previousEnd := 0
	for delta != "" {
		headerLine, remaining := takeLine(delta)
		oldStart, removed, newStart, added, ok := parseHunkHeader(headerLine)
		if !ok || oldStart != newStart || removed != added || removed == 0 || oldStart <= previousEnd || oldStart > maxTextFileBytes || removed > maxPlannedLines-len(replacements) {
			return nil, false
		}
		previousEnd = oldStart + removed - 1
		oldLines := make([]string, 0, removed)
		newLines := make([]string, 0, added)
		delta = remaining
		for delta != "" && !strings.HasPrefix(delta, "@@") {
			edit, rest := takeLine(delta)
			delta = rest
			if strings.HasPrefix(delta, "\\") {
				edit = strings.TrimSuffix(edit, "\n")
				_, delta = takeLine(delta)
			}
			if len(edit) < 2 || len(oldLines) > removed || len(newLines) > added {
				return nil, false
			}
			switch edit[0] {
			case '-':
				oldLines = append(oldLines, edit[1:])
			case '+':
				newLines = append(newLines, edit[1:])
			case ' ':
				oldLines = append(oldLines, edit[1:])
				newLines = append(newLines, edit[1:])
			default:
				return nil, false
			}
		}
		if len(oldLines) != removed || len(newLines) != added {
			return nil, false
		}
		for index, before := range oldLines {
			after := newLines[index]
			if len(before) != len(after) || strings.HasSuffix(before, "\n") != strings.HasSuffix(after, "\n") {
				return nil, false
			}
			replacements = append(replacements, lineEdit{Line: oldStart + index, Before: before, After: after})
		}
	}
	return replacements, true
}
