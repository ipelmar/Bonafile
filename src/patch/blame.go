package patch

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"strings"
	"unicode/utf8"
)

// BlameLine identifies the accepted patch that last introduced a line.
type BlameLine struct {
	Number int    `json:"number"`
	Text   string `json:"text"`
	CID    string `json:"cid"`
}

// Blame follows a text file through accepted history and attributes unchanged
// lines to their previous patch, and new or edited lines to the patch that
// introduced them.
func (h *History) Blame(ctx context.Context, name string, cids []string) ([]BlameLine, error) {
	name, err := Relative(name)
	if err != nil {
		return nil, err
	}
	if !IsLineText(name) {
		return nil, fmt.Errorf("blame is only available for text files: %s", path.Base(name))
	}
	tree := Empty()
	var previous []string
	var previousContent string
	var owners []string
	for _, cid := range cids {
		before, beforeExists := tree.Files[name]
		if err := h.replay(ctx, tree, []string{cid}); err != nil {
			return nil, err
		}
		after, afterExists := tree.Files[name]
		if beforeExists && afterExists && before.Hash == after.Hash {
			continue
		}
		var content string
		var nextLines []string
		if afterExists {
			if beforeExists && IsText(name) && after.latest != nil && after.latest.previous == before.latest {
				content, err = h.applyTextPayload(ctx, after.latest, previousContent)
				if err == nil {
					err = validateBlameText(content)
				}
			} else {
				content, err = readBlameText(ctx, h, name, after)
			}
			if err != nil {
				return nil, fmt.Errorf("read %s at %s: %w", name, cid, err)
			}
			nextLines = splitLines(content)
		}
		switch {
		case !afterExists:
			owners = nil
		case !beforeExists:
			owners = make([]string, len(nextLines))
			for i := range owners {
				owners[i] = cid
			}
		default:
			owners, err = reattribute(previous, owners, nextLines, cid)
			if err != nil {
				return nil, fmt.Errorf("attribute %s at %s: %w", name, cid, err)
			}
		}
		previousContent, previous = content, nextLines
	}
	lines := make([]BlameLine, len(previous))
	for i, line := range previous {
		lines[i] = BlameLine{Number: i + 1, Text: strings.TrimSuffix(line, "\n"), CID: owners[i]}
	}
	return lines, nil
}

func readBlameText(ctx context.Context, h *History, name string, file File) (string, error) {
	var content bytes.Buffer
	if err := h.Write(ctx, name, file, &content); err != nil {
		return "", err
	}
	text := content.String()
	if err := validateBlameText(text); err != nil {
		return "", err
	}
	return normalizeText(text), nil
}

func validateBlameText(text string) error {
	if strings.IndexByte(text, 0) >= 0 || !utf8.ValidString(text) {
		return fmt.Errorf("file content is not valid UTF-8 text")
	}
	return nil
}

func reattribute(old, owners, next []string, cid string) ([]string, error) {
	rows, cols := len(old)+1, len(next)+1
	// Bound memory for untrusted, very large files rather than return inaccurate
	// blame attribution after a whole-file fallback.
	if rows > 2_000_000/cols {
		return nil, fmt.Errorf("file is too large for exact line attribution (%d by %d lines)", len(old), len(next))
	}
	lcs := make([]uint32, rows*cols)
	for i := len(old) - 1; i >= 0; i-- {
		for j := len(next) - 1; j >= 0; j-- {
			cell := i*cols + j
			if old[i] == next[j] {
				lcs[cell] = lcs[(i+1)*cols+j+1] + 1
			} else if lcs[(i+1)*cols+j] >= lcs[i*cols+j+1] {
				lcs[cell] = lcs[(i+1)*cols+j]
			} else {
				lcs[cell] = lcs[i*cols+j+1]
			}
		}
	}
	result := make([]string, len(next))
	for i, j := 0, 0; i < len(old) && j < len(next); {
		if old[i] == next[j] {
			if i < len(owners) {
				result[j] = owners[i]
			}
			i++
			j++
			continue
		}
		if lcs[(i+1)*cols+j] >= lcs[i*cols+j+1] {
			i++
		} else {
			j++
		}
	}
	for i := range result {
		if result[i] == "" {
			result[i] = cid
		}
	}
	return result, nil
}
